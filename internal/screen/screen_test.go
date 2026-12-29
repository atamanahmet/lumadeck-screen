package screen

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type fake struct {
	lit     bool
	err     error
	applied domain.Picture
	shows   int
}

func (f *fake) Show(*image.RGBA) error                    { f.shows++; return f.err }
func (f *fake) Adjust(p domain.Picture)                   { f.applied = p }
func (f *fake) View(domain.View, image.Image) *image.RGBA { return nil }
func (f *fake) Message(string) *image.RGBA                { return nil }
func (f *fake) Set(on bool) error                         { f.lit = on; return nil }

func build(f *fake, player bool, mode domain.Mode) *Screen {
	return New(Options{Display: f, Renderer: f, Backlight: f, Player: player,
		Selection: domain.Selection{Mode: mode},
		Load:      func(string) (Frames, error) { return &frames{}, nil },
		Save:      func(domain.Selection) error { return nil },
	})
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

type frames struct {
	served int
	fit    domain.Fit
}

func (f *frames) Fit(fit domain.Fit) *image.RGBA {
	f.fit = fit
	return image.NewRGBA(image.Rect(0, 0, 1, 1))
}

func (f *frames) Next() (*image.RGBA, time.Duration) {
	f.served++
	return image.NewRGBA(image.Rect(0, 0, 1, 1)), time.Millisecond
}

func TestScreen_StepsThroughAnimation(t *testing.T) {
	source := &frames{}
	ticks := make(chan time.Time)
	s := New(Options{
		Display:  &fake{},
		Renderer: &fake{},
		Load:     func(string) (Frames, error) { return source, nil },
		Save:     func(domain.Selection) error { return nil },
		After:    func(time.Duration) <-chan time.Time { return ticks },
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if err := s.Select("rain"); err != nil {
		t.Fatal(err)
	}
	if got := s.State(); got.Showing != domain.ShowingAnimation || got.Animation != "rain" {
		t.Fatalf("state %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- s.Animate(ctx) }()
	for range 3 {
		ticks <- time.Time{}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if source.served != 4 {
		t.Errorf("served %d frames, want 4", source.served)
	}
	if err := s.Forget("rain"); err != nil || s.State().Showing != domain.ShowingIdle {
		t.Errorf("after forget: %+v, %v", s.State(), err)
	}
}

func TestScreen_ForgetWaitsForARunningSelect(t *testing.T) {
	loading, release := make(chan struct{}), make(chan struct{})
	s := New(Options{
		Display:  &fake{},
		Renderer: &fake{},
		Load: func(string) (Frames, error) {
			close(loading)
			<-release
			return &frames{}, nil
		},
		Save: func(domain.Selection) error { return nil },
	})
	selected, forgotten := make(chan error), make(chan error)
	go func() { selected <- s.Select("rain") }()
	<-loading
	go func() { forgotten <- s.Forget("rain") }()
	select {
	case <-forgotten:
		t.Fatal("Forget() did not wait")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := errors.Join(<-selected, <-forgotten); err != nil {
		t.Fatal(err)
	}
	if got := s.State().Animation; got != "" {
		t.Errorf("animation %q stays selected", got)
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

func TestScreen_AppliesPictureExceptWhenOff(t *testing.T) {
	f := &fake{}
	s := build(f, false, domain.ModeAuto)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if f.applied != domain.DefaultPicture() {
		t.Errorf("start applied %+v", f.applied)
	}
	changed, stop := s.Watch()
	defer stop()
	want := domain.Picture{Brightness: 80, Contrast: 120, Gamma: 130, Saturation: 90, Fit: domain.FitFill}
	shows := f.shows
	if err := s.SetPicture(want); err != nil {
		t.Fatal(err)
	}
	if f.applied != want || f.shows != shows+1 || s.State().Picture != want || len(changed) != 1 {
		t.Errorf("applied %+v, shows %d, state %+v", f.applied, f.shows-shows, s.State())
	}
	if err := s.SetMode(domain.ModeOff); err != nil {
		t.Fatal(err)
	}
	if f.applied != domain.DefaultPicture() || s.State().Picture != want {
		t.Errorf("off applied %+v, state %+v", f.applied, s.State().Picture)
	}
}

func TestScreen_RefitsTheShownFrame(t *testing.T) {
	source := &frames{}
	s := build(&fake{}, false, domain.ModeAuto)
	s.options.Load = func(string) (Frames, error) { return source, nil }
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if err := s.Select("rain"); err != nil || source.fit != domain.FitInside {
		t.Fatalf("select used %q, %v", source.fit, err)
	}
	settings := domain.DefaultPicture()
	settings.Fit = domain.FitStretch
	if err := s.SetPicture(settings); err != nil {
		t.Fatal(err)
	}
	if source.fit != domain.FitStretch || source.served != 1 {
		t.Errorf("fit %q after %d frames, want stretch and 1", source.fit, source.served)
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
