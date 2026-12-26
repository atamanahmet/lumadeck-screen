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

// Display shows a picture.
type Display interface {
	Show(*image.RGBA) error
}

// Renderer turns a view into a picture.
type Renderer interface {
	View(view domain.View, cover image.Image) *image.RGBA
	Cover(data []byte) image.Image
}

type follower struct {
	writer   io.Writer
	display  Display
	renderer Renderer
	view     domain.View
	cover    image.Image
	coverKey domain.CoverKey
	pending  map[string]domain.CoverKey
	sent     int
}

// Follow draws each change until the player closes the connection.
func Follow(r io.Reader, w io.Writer, display Display, renderer Renderer) error {
	f := &follower{
		writer:   w,
		display:  display,
		renderer: renderer,
		view:     domain.NewView(),
		pending:  map[string]domain.CoverKey{},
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
	default:
		var used bool
		if used, err = f.reply(m); !used {
			return err
		}
	}
	if err != nil {
		return err
	}
	return f.display.Show(f.renderer.View(f.view, f.cover))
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
	f.cover, f.coverKey = nil, key
	if key == (domain.CoverKey{}) {
		return nil
	}
	id, err := f.send("disc.cover")
	if err != nil {
		return err
	}
	f.pending[id] = key
	return nil
}

func (f *follower) reply(m protocol.Message) (bool, error) {
	wanted, ok := f.pending[m.ID]
	delete(f.pending, m.ID)
	data, err := protocol.Cover(m)
	if err != nil {
		return false, err
	}
	if !ok || wanted != f.coverKey || data == nil {
		return false, nil
	}
	f.cover = f.renderer.Cover(data)
	return true, nil
}
