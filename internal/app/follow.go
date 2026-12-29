// Package app follows the player and keeps the display up to date.
package app

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"io"
	"strconv"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/protocol"
)

// Sink takes what was learned about the player. An error ends following.
type Sink interface {
	Playing(view domain.View, cover image.Image) error
	Lost(problem domain.Problem) error
}

// Covers turns cover data into a picture, nil when it cannot be used.
type Covers interface {
	Cover(data []byte) image.Image
}

// Folders gives the cover of a folder of the music folder, nil when there is none.
type Folders interface {
	Folder(dir string) image.Image
}

type follower struct {
	writer   io.Writer
	sink     Sink
	covers   Covers
	folders  Folders
	view     domain.View
	cover    image.Image
	coverKey domain.CoverKey
	// coverID is the request id of the cover still awaited.
	coverID string
	sent    int
}

// Follow passes on each change until the player closes the connection.
func Follow(r io.Reader, w io.Writer, sink Sink, covers Covers, folders Folders) error {
	f := &follower{
		writer:  w,
		sink:    sink,
		covers:  covers,
		folders: folders,
		view:    domain.NewView(),
	}
	subscribeID, err := f.send("subscribe")
	if err != nil {
		return err
	}
	reader := bufio.NewReaderSize(r, protocol.MaxLine+1)
	for {
		line, err := reader.ReadSlice('\n')
		switch {
		case errors.Is(err, io.EOF) && len(line) == 0:
			return nil
		case errors.Is(err, io.EOF), errors.Is(err, bufio.ErrBufferFull):
			return fmt.Errorf("%w: line too long or cut off", protocol.ErrProtocol)
		case err != nil:
			return fmt.Errorf("read from player: %w", err)
		}
		if err := f.handle(line, subscribeID); err != nil {
			return err
		}
	}
}

func (f *follower) send(cmd string) (string, error) {
	f.sent++
	id := strconv.Itoa(f.sent)
	line, err := protocol.Request(id, cmd)
	if err != nil {
		return "", err
	}
	if _, err := f.writer.Write(line); err != nil {
		return "", fmt.Errorf("write to player: %w", err)
	}
	return id, nil
}

func (f *follower) handle(line []byte, subscribeID string) error {
	m, err := protocol.Decode(line)
	if err != nil {
		return err
	}
	switch {
	case m.Event != "":
		err = f.event(m)
	case m.ID == subscribeID:
		if !m.OK {
			return fmt.Errorf("%w: subscribe was refused", protocol.ErrProtocol)
		}
		return nil
	case f.coverID != "" && m.ID == f.coverID:
		var drawn bool
		if drawn, err = f.reply(m); !drawn {
			return err
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return f.sink.Playing(f.view, f.cover)
}

func (f *follower) event(m protocol.Message) error {
	view, err := protocol.Apply(f.view, m)
	if err != nil {
		return err
	}
	f.view = view
	key := view.CoverKey()
	if key == f.coverKey {
		return nil
	}
	f.cover, f.coverKey, f.coverID = nil, key, ""
	if key == (domain.CoverKey{}) {
		return nil
	}
	if key.Folder != "" {
		f.cover = f.folders.Folder(key.Folder)
		return nil
	}
	id, err := f.send("disc.cover")
	if err != nil {
		return err
	}
	f.coverID = id
	return nil
}

func (f *follower) reply(m protocol.Message) (bool, error) {
	f.coverID = ""
	data, err := protocol.Cover(m)
	if err != nil || data == nil {
		return false, err
	}
	f.cover = f.covers.Cover(data)
	return true, nil
}
