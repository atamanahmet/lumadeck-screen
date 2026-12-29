// Package screen decides what is on the panel. It is the only user of the panel.
package screen

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"sync"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

// ErrUnavailable means the mode needs a player and none is configured.
var ErrUnavailable = errors.New("no player is configured")

// Display shows a picture with the colour settings.
type Display interface {
	Show(*image.RGBA) error
	Adjust(domain.Picture)
}

// Renderer makes the pictures.
type Renderer interface {
	View(view domain.View, cover image.Image) *image.RGBA
	Message(text string) *image.RGBA
}

// Backlight switches the panel light.
type Backlight interface {
	Set(on bool) error
}

// Frames gives the pictures of an animation. A zero time means the picture never changes.
type Frames interface {
	Next() (*image.RGBA, time.Duration)
	// Fit changes the scaling and returns the current picture again.
	Fit(domain.Fit) *image.RGBA
}

// Options are the parts of a screen. Backlight may be nil.
type Options struct {
	Display   Display
	Renderer  Renderer
	Backlight Backlight
	Player    bool
	// Selection is the saved choice.
	Selection domain.Selection
	// Load reads an installed animation.
	Load func(name string) (Frames, error)
	// Save keeps the selection over a restart.
	Save func(domain.Selection) error
	// After is time.After when nil.
	After func(time.Duration) <-chan time.Time
}

// Screen holds the mode and the latest player news. It is safe for concurrent use.
type Screen struct {
	mu sync.Mutex
	// choosing lets one selection be loaded or dropped at a time.
	choosing sync.Mutex
	options  Options
	mode     domain.Mode
	settings domain.Picture
	link     domain.PlayerLink
	problem  domain.Problem
	view     domain.View
	cover    image.Image
	state    domain.ScreenState
	name     string
	frames   Frames
	frame    *image.RGBA
	delay    time.Duration
	wake     chan struct{}
	watchers map[chan struct{}]struct{}
	failed   chan error
}

// New returns a screen. Start draws the first picture.
func New(options Options) *Screen {
	s := &Screen{
		options:  options,
		mode:     options.Selection.Mode,
		settings: options.Selection.Picture,
		wake:     make(chan struct{}, 1),
		link:     domain.PlayerUnreachable,
		view:     domain.NewView(),
		watchers: map[chan struct{}]struct{}{},
		failed:   make(chan error, 1),
	}
	if !options.Player {
		s.link = domain.PlayerDisabled
	}
	if !s.mode.Valid() || (s.mode == domain.ModeNowPlaying && !options.Player) {
		s.mode = domain.ModeAuto
	}
	if !s.settings.Valid() {
		s.settings = domain.DefaultPicture()
	}
	if s.options.After == nil {
		s.options.After = time.After
	}
	return s
}

// Start loads the saved animation and draws the first picture.
func (s *Screen) Start() error {
	var frames Frames
	name := s.options.Selection.Animation
	if name != "" {
		var err error
		if frames, err = s.options.Load(name); err != nil {
			log.Printf("saved animation %q: %v", name, err)
			name, frames = "", nil
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.use(name, frames)
	return s.draw()
}

// Select loads, saves and shows an animation. The mode stays as it is.
func (s *Screen) Select(name string) error {
	s.choosing.Lock()
	defer s.choosing.Unlock()
	frames, err := s.options.Load(name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.save(s.mode, name, s.settings); err != nil {
		return err
	}
	s.use(name, frames)
	return s.draw()
}

// Forget drops the animation when it is the selected one.
func (s *Screen) Forget(name string) error {
	s.choosing.Lock()
	defer s.choosing.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if name != s.name {
		return nil
	}
	if err := s.save(s.mode, "", s.settings); err != nil {
		return err
	}
	s.use("", nil)
	return s.draw()
}

// Animate steps through the frames while an animation shows, until ctx ends or the panel fails.
func (s *Screen) Animate(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.wake:
		case <-s.tick():
			if err := s.step(); err != nil {
				return err
			}
		}
	}
}

func (s *Screen) tick() <-chan time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Showing != domain.ShowingAnimation || s.delay <= 0 {
		return nil
	}
	return s.options.After(s.delay)
}

func (s *Screen) step() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Showing != domain.ShowingAnimation {
		return nil
	}
	s.frame, s.delay = s.frames.Next()
	return s.draw()
}

func (s *Screen) use(name string, frames Frames) {
	s.name, s.frames, s.frame, s.delay = name, frames, nil, 0
	if frames != nil {
		frames.Fit(s.settings.Fit)
		s.frame, s.delay = frames.Next()
	}
}

func (s *Screen) save(mode domain.Mode, name string, settings domain.Picture) error {
	if err := s.options.Save(domain.Selection{Mode: mode, Animation: name, Picture: settings}); err != nil {
		return fmt.Errorf("save selection: %w", err)
	}
	return nil
}

// Playing takes a new view of the player.
func (s *Screen) Playing(view domain.View, cover image.Image) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.link, s.problem = domain.PlayerConnected, domain.Problem{}
	s.view, s.cover = view, cover
	return s.draw()
}

// Lost records that the player cannot be followed.
func (s *Screen) Lost(problem domain.Problem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.link, s.problem = domain.PlayerUnreachable, problem
	s.view, s.cover = domain.NewView(), nil
	return s.draw()
}

// SetMode saves and shows a mode. The mode must be valid.
func (s *Screen) SetMode(mode domain.Mode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode == domain.ModeNowPlaying && !s.options.Player {
		return ErrUnavailable
	}
	if err := s.save(mode, s.name, s.settings); err != nil {
		return err
	}
	s.mode = mode
	return s.draw()
}

// SetPicture saves and applies the picture settings. They must be valid.
func (s *Screen) SetPicture(settings domain.Picture) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.save(s.mode, s.name, settings); err != nil {
		return err
	}
	if s.frames != nil && settings.Fit != s.settings.Fit {
		s.frame = s.frames.Fit(settings.Fit)
	}
	s.settings = settings
	return s.draw()
}

// State returns the current state.
func (s *Screen) State() domain.ScreenState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Watch signals on the channel after the state changed. Call stop when done.
func (s *Screen) Watch() (changed <-chan struct{}, stop func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	watcher := make(chan struct{}, 1)
	s.watchers[watcher] = struct{}{}
	return watcher, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, watcher)
	}
}

// Failed reports that the panel cannot be driven.
func (s *Screen) Failed() <-chan error {
	return s.failed
}

// Off blanks the panel and switches the light off.
func (s *Screen) Off() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.options.Display.Adjust(domain.DefaultPicture())
	return errors.Join(s.options.Display.Show(s.options.Renderer.Message("")), s.light(false))
}

func (s *Screen) draw() error {
	picture, showing := s.picture()
	if showing == domain.ShowingOff {
		s.options.Display.Adjust(domain.DefaultPicture())
	} else {
		s.options.Display.Adjust(s.settings)
	}
	err := s.options.Display.Show(picture)
	if err == nil {
		err = s.light(showing != domain.ShowingOff)
	}
	if err != nil {
		select {
		case s.failed <- err:
		default:
		}
		return err
	}
	state := domain.ScreenState{Mode: s.mode, Showing: showing, Animation: s.name, Player: s.link, Problem: s.problem, Picture: s.settings}
	if state != s.state {
		previous := s.state
		previous.Picture = state.Picture
		s.state = state
		if previous != state {
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
		for watcher := range s.watchers {
			select {
			case watcher <- struct{}{}:
			default:
			}
		}
	}
	return nil
}

func (s *Screen) picture() (*image.RGBA, domain.Showing) {
	render := s.options.Renderer
	switch {
	case s.mode == domain.ModeOff:
		return render.Message(""), domain.ShowingOff
	case s.mode == domain.ModeAnimation || s.link == domain.PlayerDisabled:
		return s.ambient()
	case s.link == domain.PlayerUnreachable:
		text := s.problem.Message
		if text == "" {
			text = "Connecting"
		}
		return render.Message(text), domain.ShowingMessage
	case s.mode == domain.ModeAuto && !busy(s.view):
		return s.ambient()
	}
	return render.View(s.view, s.cover), domain.ShowingNowPlaying
}

// ambient is the selected animation, or a still picture without one.
func (s *Screen) ambient() (*image.RGBA, domain.Showing) {
	if s.frame == nil {
		return s.options.Renderer.Message("lumadeck"), domain.ShowingIdle
	}
	return s.frame, domain.ShowingAnimation
}

func (s *Screen) light(on bool) error {
	if s.options.Backlight == nil {
		return nil
	}
	return s.options.Backlight.Set(on)
}

// busy tells whether the player has something the user should see.
func busy(view domain.View) bool {
	return view.Status != "stopped" || view.ErrorCode != "" || view.Drive == "lost" || view.Drive == "not_answering"
}
