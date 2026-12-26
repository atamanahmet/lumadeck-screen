package screen

import (
	"errors"
	"image"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type fake struct {
	lit bool
	err error
}

func (f *fake) Show(*image.RGBA) error                    { return f.err }
func (f *fake) View(domain.View, image.Image) *image.RGBA { return nil }
func (f *fake) Message(string) *image.RGBA                { return nil }
func (f *fake) Set(on bool) error                         { f.lit = on; return nil }

func build(f *fake, player bool, mode domain.Mode) *Screen {
	return New(Options{Display: f, Renderer: f, Backlight: f, Player: player, Mode: mode, Save: func(domain.Mode) error { return nil }})
}

func TestScreen_ShowsByModeAndPlayer(t *testing.T) {
	playing := domain.View{Status: "playing", Drive: "ready"}
	stopped := domain.View{Status: "stopped", Drive: "ready"}
	lost := domain.View{Status: "stopped", Drive: "lost"}
	for _, test := range []struct {
		name string
		mode domain.Mode
		view *domain.View
		want domain.Showing
		lit  bool
	}{
		{"auto, not connected", domain.ModeAuto, nil, domain.ShowingMessage, true},
		{"auto, playing", domain.ModeAuto, &playing, domain.ShowingNowPlaying, true},
		{"auto, stopped", domain.ModeAuto, &stopped, domain.ShowingIdle, true},
		{"auto, drive lost", domain.ModeAuto, &lost, domain.ShowingNowPlaying, true},
		{"now playing, stopped", domain.ModeNowPlaying, &stopped, domain.ShowingNowPlaying, true},
		{"animation, not connected", domain.ModeAnimation, nil, domain.ShowingIdle, true},
		{"off, playing", domain.ModeOff, &playing, domain.ShowingOff, false},
	} {
		f := &fake{}
		s := build(f, true, test.mode)
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		if test.view != nil {
			if err := s.Playing(*test.view, nil); err != nil {
				t.Fatal(err)
			}
		}
		if got := s.State().Showing; got != test.want || f.lit != test.lit {
			t.Errorf("%s: showing %q lit %v, want %q %v", test.name, got, f.lit, test.want, test.lit)
		}
	}
}

func TestScreen_WithoutPlayer(t *testing.T) {
	s := build(&fake{}, false, domain.ModeNowPlaying)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if got := s.State(); got.Mode != domain.ModeAuto || got.Showing != domain.ShowingIdle || got.Player != domain.PlayerDisabled {
		t.Errorf("state %+v", got)
	}
	if err := s.SetMode(domain.ModeNowPlaying); !errors.Is(err, ErrUnavailable) {
		t.Errorf("SetMode() = %v, want %v", err, ErrUnavailable)
	}
}

func TestScreen_SignalsChangesAndFailure(t *testing.T) {
	f := &fake{}
	s := build(f, true, domain.ModeAuto)
	changed, stop := s.Watch()
	defer stop()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 {
		t.Fatal("no signal for the first state")
	}
	<-changed
	f.err = errors.New("spi gone")
	if err := s.SetMode(domain.ModeOff); !errors.Is(err, f.err) {
		t.Errorf("SetMode() = %v, want %v", err, f.err)
	}
	if len(s.Failed()) != 1 || len(changed) != 0 {
		t.Errorf("failed %d changed %d, want 1 and 0", len(s.Failed()), len(changed))
	}
}
