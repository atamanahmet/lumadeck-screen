package app

import (
	"context"
	"errors"
	"image"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type sink struct {
	messages []string
	err      error
}

func (s *sink) Playing(domain.View, image.Image) error { return nil }

func (s *sink) Lost(problem domain.Problem) error {
	s.messages = append(s.messages, problem.Message)
	return s.err
}

func (s *sink) Cover([]byte) image.Image { return nil }

type connection struct{ io.Reader }

func (connection) Write(b []byte) (int, error) { return len(b), nil }

func (connection) Close() error { return nil }

func TestRunner_ShowsEachProblemAndReconnectsSlower(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	answers := []func() (io.ReadWriteCloser, error){
		func() (io.ReadWriteCloser, error) { return nil, errors.New("refused") },
		func() (io.ReadWriteCloser, error) { return nil, errors.New("refused") },
		func() (io.ReadWriteCloser, error) { return nil, fs.ErrPermission },
		func() (io.ReadWriteCloser, error) { return connection{strings.NewReader("junk\n")}, nil },
		func() (io.ReadWriteCloser, error) { return connection{strings.NewReader(state)}, nil },
	}
	out := &sink{}
	var waits []time.Duration
	reports := 0
	err := Runner{
		Dial: func(context.Context) (io.ReadWriteCloser, error) {
			answer := answers[0]
			answers = answers[1:]
			return answer()
		},
		Sink:   out,
		Covers: out,
		After: func(d time.Duration) <-chan time.Time {
			waits = append(waits, d)
			if len(answers) == 0 {
				cancel()
				return nil
			}
			done := make(chan time.Time, 1)
			done <- time.Time{}
			return done
		},
		Report: func(error) { reports++ },
	}.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	messages := []string{"Player offline", "Player offline", "No player access", "Bad player data", "Player offline"}
	if !reflect.DeepEqual(out.messages, messages) {
		t.Errorf("messages %q, want %q", out.messages, messages)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, time.Second}
	if !reflect.DeepEqual(waits, want) || reports != 4 {
		t.Errorf("waits %v reports %d, want %v and 4", waits, reports, want)
	}
}

func TestRunner_BadDataAfterAnEventStillReconnectsSlower(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &sink{}
	var waits []time.Duration
	reports := 0
	err := Runner{
		Dial: func(context.Context) (io.ReadWriteCloser, error) {
			return connection{strings.NewReader(state + "junk\n")}, nil
		},
		Sink:   out,
		Covers: out,
		After: func(d time.Duration) <-chan time.Time {
			waits = append(waits, d)
			if len(waits) == 3 {
				cancel()
				return nil
			}
			done := make(chan time.Time, 1)
			done <- time.Time{}
			return done
		},
		Report: func(error) { reports++ },
	}.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if !reflect.DeepEqual(waits, want) || reports != 1 {
		t.Errorf("waits %v reports %d, want %v and 1", waits, reports, want)
	}
}

func TestRunner_StopsWhenTheDisplayFails(t *testing.T) {
	broken := errors.New("spi gone")
	out := &sink{err: broken}
	err := Runner{
		Dial:   func(context.Context) (io.ReadWriteCloser, error) { return nil, errors.New("refused") },
		Sink:   out,
		Covers: out,
	}.Run(context.Background())
	if !errors.Is(err, broken) {
		t.Errorf("Run() = %v, want %v", err, broken)
	}
}
