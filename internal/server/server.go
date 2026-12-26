// Package server answers clients of the control socket.
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
)

const (
	maxClients = 8
	writeLimit = 10 * time.Second
)

// Screen is what clients can read and change.
type Screen interface {
	State() domain.ScreenState
	SetMode(domain.Mode) error
	Watch() (<-chan struct{}, func())
}

type answer struct {
	line      []byte
	subscribe *bool
}

// Serve answers clients until ctx ends or the listener fails. It closes the listener.
func Serve(ctx context.Context, listener net.Listener, target Screen) error {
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
				handle(ctx, connection, target)
			})
		default:
			connection.Close()
		}
	}
}

func handle(ctx context.Context, connection net.Conn, target Screen) {
	defer connection.Close()
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	changed, stop := target.Watch()
	defer stop()
	answers := make(chan answer)
	done := make(chan struct{})
	go func() {
		defer close(done)
		write(connection, target, answers, changed)
	}()
	read(connection, target, answers)
	close(answers)
	<-done
}

func read(connection net.Conn, target Screen, answers chan<- answer) {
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
		reply, err := respond(line, target)
		if err != nil {
			log.Print(err)
			return
		}
		answers <- reply
	}
}

// write is the only writer of a connection. It keeps reading answers after a failure.
func write(connection net.Conn, target Screen, answers <-chan answer, changed <-chan struct{}) {
	subscribed, broken := false, false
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
	sendState := func() {
		line, err := control.Event("screen", control.State(target.State()))
		if err != nil {
			log.Print(err)
			return
		}
		send(line)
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
				if subscribed {
					sendState()
				}
			}
		case <-changed:
			if subscribed {
				sendState()
			}
		}
	}
}

func respond(line []byte, target Screen) (answer, error) {
	request, failure := control.Parse(line)
	var result any
	var subscribe *bool
	if failure == nil {
		result, subscribe, failure = run(request, target)
	}
	var encoded []byte
	var err error
	if failure != nil {
		encoded, err = control.Fail(request.ID, failure)
	} else {
		encoded, err = control.OK(request.ID, result)
	}
	return answer{line: encoded, subscribe: subscribe}, err
}

func run(request control.Request, target Screen) (any, *bool, *control.Error) {
	invalid := &control.Error{Code: control.CodeInvalidArgs, Message: "args are not valid for this command"}
	var args struct {
		Mode   domain.Mode `json:"mode"`
		Topics *[]string   `json:"topics"`
	}
	if len(request.Args) > 0 {
		if err := json.Unmarshal(request.Args, &args); err != nil {
			return nil, nil, invalid
		}
	}
	switch request.Cmd {
	case "hello":
		return map[string]any{
			"server":   map[string]string{"name": "lumadeck-screen", "version": "dev"},
			"versions": []int{1},
			"features": []string{"modes"},
		}, nil, nil
	case "subscribe":
		wanted := true
		if args.Topics != nil {
			for _, topic := range *args.Topics {
				if topic != "screen" && topic != "animations" {
					return nil, nil, invalid
				}
			}
			wanted = slices.Contains(*args.Topics, "screen")
		}
		return nil, &wanted, nil
	case "screen.state":
		return control.State(target.State()), nil, nil
	case "screen.set_mode":
		if !args.Mode.Valid() {
			return nil, nil, invalid
		}
		err := target.SetMode(args.Mode)
		switch {
		case errors.Is(err, screen.ErrUnavailable):
			return nil, nil, &control.Error{Code: control.CodeUnavailable, Message: err.Error()}
		case err != nil:
			log.Print(err)
			return nil, nil, &control.Error{Code: control.CodeInternal, Message: "the mode could not be set"}
		}
		return control.State(target.State()), nil, nil
	}
	return nil, nil, &control.Error{Code: control.CodeUnknownCommand, Message: "unknown command"}
}
