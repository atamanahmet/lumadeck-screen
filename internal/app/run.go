package app

import (
	"context"
	"errors"
	"image"
	"io"
	"io/fs"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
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
	Dial    Dial
	Sink    Sink
	Covers  Covers
	Folders Folders
	// After is time.After outside tests.
	After func(time.Duration) <-chan time.Time
	// Report receives a problem when it first appears.
	Report func(error)
}

type watched struct {
	Sink
	heard bool
}

// Playing remembers that the player sent something.
func (w *watched) Playing(view domain.View, cover image.Image) error {
	w.heard = true
	return w.Sink.Playing(view, cover)
}

// Run follows the player until ctx ends or the sink fails.
func (r Runner) Run(ctx context.Context) error {
	wait, shown := firstWait, domain.Problem{}
	for {
		sink := &watched{Sink: r.Sink}
		err := r.session(ctx, sink)
		if ctx.Err() != nil {
			return nil
		}
		if sink.heard && !errors.Is(err, protocol.ErrProtocol) {
			wait, shown = firstWait, domain.Problem{}
		}
		found := problem(err)
		if sinkErr := r.Sink.Lost(found); sinkErr != nil {
			return errors.Join(err, sinkErr)
		}
		if found != shown {
			shown = found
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

func (r Runner) session(ctx context.Context, sink Sink) error {
	connection, err := r.Dial(ctx)
	if err != nil {
		return err
	}
	defer connection.Close()
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	return Follow(connection, connection, sink, r.Covers, r.Folders)
}

func problem(err error) domain.Problem {
	switch {
	case errors.Is(err, protocol.ErrProtocol):
		return domain.Problem{Code: "bad_player_data", Message: "Bad player data"}
	case errors.Is(err, fs.ErrPermission):
		return domain.Problem{Code: "player_denied", Message: "No player access"}
	}
	return domain.Problem{Code: "player_offline", Message: "Player offline"}
}
