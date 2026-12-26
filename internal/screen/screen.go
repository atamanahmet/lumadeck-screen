// Package screen decides what is on the panel. It is the only user of the panel.
package screen

import (
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

// ErrUnavailable means the mode needs a player and none is configured.
var ErrUnavailable = errors.New("no player is configured")

// Display shows a picture.
type Display interface {
	Show(*image.RGBA) error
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

// Options are the parts of a screen. Backlight may be nil.
type Options struct {
	Display   Display
	Renderer  Renderer
	Backlight Backlight
	Player    bool
	Mode      domain.Mode
	// Save keeps the mode over a restart.
	Save func(domain.Mode) error
}

// Screen holds the mode and the latest player news. It is safe for concurrent use.
type Screen struct {
	mu       sync.Mutex
	options  Options
	mode     domain.Mode
	link     domain.PlayerLink
	problem  domain.Problem
	view     domain.View
	cover    image.Image
	state    domain.ScreenState
	watchers map[chan struct{}]struct{}
	failed   chan error
}

// New returns a screen. Start draws the first picture.
func New(options Options) *Screen {
	s := &Screen{
		options:  options,
		mode:     options.Mode,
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
	return s
}

// Start draws the first picture.
func (s *Screen) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.draw()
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
	if err := s.options.Save(mode); err != nil {
		return fmt.Errorf("save mode: %w", err)
	}
	s.mode = mode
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
	return errors.Join(s.options.Display.Show(s.options.Renderer.Message("")), s.light(false))
}

func (s *Screen) draw() error {
	picture, showing := s.picture()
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
	state := domain.ScreenState{Mode: s.mode, Showing: showing, Player: s.link, Problem: s.problem}
	if state != s.state {
		s.state = state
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
		return render.Message("lumadeck"), domain.ShowingIdle
	case s.link == domain.PlayerUnreachable:
		text := s.problem.Message
		if text == "" {
			text = "Connecting"
		}
		return render.Message(text), domain.ShowingMessage
	case s.mode == domain.ModeAuto && !busy(s.view):
		return render.Message("lumadeck"), domain.ShowingIdle
	}
	return render.View(s.view, s.cover), domain.ShowingNowPlaying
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
