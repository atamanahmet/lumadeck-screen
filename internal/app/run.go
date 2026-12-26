package app

import (
	"context"
	"errors"
	"image"
	"io"
	"io/fs"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/protocol"
)

const (
	firstWait = time.Second
	lastWait  = 30 * time.Second
)

// Dial opens a connection to the player.
type Dial func(context.Context) (io.ReadWriteCloser, error)

// Runner keeps following the player across lost connections.
type Runner struct {
	Dial     Dial
	Display  Display
	Renderer Renderer
	// After is time.After outside tests.
	After func(time.Duration) <-chan time.Time
	// Report receives a problem when it first shows on the screen.
	Report func(error)
}

type watched struct {
	Display
	drew bool
}

// Show remembers that the player sent something to draw.
func (w *watched) Show(picture *image.RGBA) error {
	w.drew = true
	return w.Display.Show(picture)
}

// Run shows the player, or what is wrong with it, until ctx ends or the display fails.
func (r Runner) Run(ctx context.Context) error {
	wait, shown := firstWait, ""
	for {
		display := &watched{Display: r.Display}
		err := r.session(ctx, display)
		if ctx.Err() != nil {
			return nil
		}
		if display.drew {
			wait, shown = firstWait, ""
		}
		text := problem(err)
		if showErr := r.Display.Show(r.Renderer.Message(text)); showErr != nil {
			return errors.Join(err, showErr)
		}
		if text != shown {
			shown = text
			if err == nil {
				err = errors.New("player closed the connection")
			}
			r.Report(err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-r.After(wait):
		}
		wait = min(wait*2, lastWait)
	}
}

func (r Runner) session(ctx context.Context, display Display) error {
	connection, err := r.Dial(ctx)
	if err != nil {
		return err
	}
	defer connection.Close()
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	return Follow(connection, connection, display, r.Renderer)
}

func problem(err error) string {
	switch {
	case errors.Is(err, protocol.ErrProtocol):
		return "Bad player data"
	case errors.Is(err, fs.ErrPermission):
		return "No player access"
	}
	return "Player offline"
}
