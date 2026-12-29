// Package server answers clients of the control socket.
package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/library"
)

const (
	maxClients = 8
	writeLimit = 10 * time.Second
)

// Screen is what clients can read and change.
type Screen interface {
	State() domain.ScreenState
	SetMode(domain.Mode) error
	SetPicture(domain.Picture) error
	Select(name string) error
	Forget(name string) error
	Watch() (<-chan struct{}, func())
}

// Library is the store of animations.
type Library interface {
	List() []domain.Animation
	Begin(name string, size int64, sum string) (*library.Upload, error)
	Remove(name string) error
	Thumbnail(name string) ([]byte, error)
	Watch() (<-chan struct{}, func())
}

type answer struct {
	line      []byte
	subscribe *topics
}

// Serve answers clients until ctx ends or the listener fails. It closes the listener.
func Serve(ctx context.Context, listener net.Listener, target Screen, store Library) error {
	var clients sync.WaitGroup
	defer clients.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { listener.Close() })()
	slots := make(chan struct{}, maxClients)
	for {
		connection, err := listener.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("accept client: %w", err)
		}
		select {
		case slots <- struct{}{}:
			clients.Go(func() {
				defer func() { <-slots }()
				handle(ctx, connection, &session{screen: target, library: store})
			})
		default:
			connection.Close()
		}
	}
}

func handle(ctx context.Context, connection net.Conn, client *session) {
	defer connection.Close()
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	defer client.close()
	screenChanged, stopScreen := client.screen.Watch()
	defer stopScreen()
	listChanged, stopList := client.library.Watch()
	defer stopList()
	answers := make(chan answer)
	done := make(chan struct{})
	go func() {
		defer close(done)
		write(connection, client, answers, screenChanged, listChanged)
	}()
	read(connection, client, answers)
	close(answers)
	<-done
}

func read(connection net.Conn, client *session, answers chan<- answer) {
	reader := bufio.NewReaderSize(connection, control.MaxLine)
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			failure, encodeErr := control.Fail("", &control.Error{Code: control.CodeBadRequest, Message: "line too long"})
			if encodeErr == nil {
				answers <- answer{line: failure}
			}
			return
		}
		if err != nil {
			return
		}
		reply, err := client.respond(line)
		if err != nil {
			log.Print(err)
			return
		}
		answers <- reply
	}
}

// write is the only writer of a connection. It keeps reading answers after a failure.
func write(connection net.Conn, client *session, answers <-chan answer, screenChanged, listChanged <-chan struct{}) {
	var subscribed topics
	broken := false
	send := func(line []byte) {
		if broken {
			return
		}
		err := connection.SetWriteDeadline(time.Now().Add(writeLimit))
		if err == nil {
			_, err = connection.Write(line)
		}
		if err != nil {
			broken = true
			connection.Close()
		}
	}
	event := func(name string, data any) {
		line, err := control.Event(name, data)
		if err != nil {
			log.Print(err)
			return
		}
		send(line)
	}
	sendScreen := func() {
		if subscribed.screen {
			event(topicScreen, control.State(client.screen.State()))
		}
	}
	sendList := func() {
		if subscribed.animations {
			event(topicAnimations, control.Animations(client.library.List()))
		}
	}
	for {
		select {
		case next, open := <-answers:
			if !open {
				return
			}
			send(next.line)
			if next.subscribe != nil {
				subscribed = *next.subscribe
				sendScreen()
				sendList()
			}
		case <-screenChanged:
			sendScreen()
		case <-listChanged:
			sendList()
		}
	}
}
