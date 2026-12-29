// Package library keeps the installed animations in one folder.
package library

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/atamanahmet/lumadeck-screen/internal/animation"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const (
	suffix          = ".gif"
	thumbnailSuffix = ".thumb"
	maxThumbnail    = 128 << 10
	maxFiles        = 100
	maxTotal        = 100 << 20
)

// Errors a client can act on.
var (
	ErrNotFound = errors.New("no such animation")
	ErrExists   = errors.New("an animation has this name already")
	ErrTooLarge = errors.New("the file is too large")
	ErrNoSpace  = errors.New("no room for another animation")
	ErrBusy     = errors.New("another upload is running")
	ErrUpload   = errors.New("upload is not valid")
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Library holds the installed animations. It is safe for concurrent use.
type Library struct {
	mu        sync.Mutex
	folder    string
	installed map[string]domain.Animation
	upload    *Upload
	uploads   int
	watchers  map[chan struct{}]struct{}
}

// Open reads the folder and makes it when missing. Unusable files are left alone and not listed.
func Open(folder string) (*Library, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, fmt.Errorf("make animation folder: %w", err)
	}
	if err := os.Remove(filepath.Join(folder, uploadFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove old upload: %w", err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("read animation folder: %w", err)
	}
	l := &Library{folder: folder, installed: map[string]domain.Animation{}, watchers: map[chan struct{}]struct{}{}}
	for _, entry := range entries {
		name, found := strings.CutSuffix(entry.Name(), suffix)
		if !found || !validName.MatchString(name) || !entry.Type().IsRegular() {
			continue
		}
		if data, err := l.read(name); err == nil {
			if info, err := animation.Inspect(data); err == nil {
				l.installed[name] = describe(name, data, info)
			}
		}
	}
	return l, nil
}

// List returns the installed animations by name.
func (l *Library) List() []domain.Animation {
	l.mu.Lock()
	defer l.mu.Unlock()
	list := make([]domain.Animation, 0, len(l.installed))
	for _, a := range l.installed {
		list = append(list, a)
	}
	slices.SortFunc(list, func(a, b domain.Animation) int { return cmp.Compare(a.Name, b.Name) })
	return list
}

// Load decodes an installed animation.
func (l *Library) Load(name string) (*animation.Player, error) {
	l.mu.Lock()
	_, ok := l.installed[name]
	l.mu.Unlock()
	if !ok {
		return nil, ErrNotFound
	}
	data, err := l.read(name)
	if err != nil {
		return nil, err
	}
	return animation.Open(data)
}

// Thumbnail returns the thumbnail file of an installed animation.
func (l *Library) Thumbnail(name string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.installed[name]; !ok {
		return nil, ErrNotFound
	}
	data, err := readLimited(l.thumbnailPath(name), maxThumbnail)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, animation.ErrInvalid) {
		return nil, ErrNotFound
	}
	return data, err
}

// Remove deletes an installed animation.
func (l *Library) Remove(name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.installed[name]; !ok {
		return ErrNotFound
	}
	for _, path := range []string{l.thumbnailPath(name), l.path(name)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove animation: %w", err)
		}
	}
	delete(l.installed, name)
	l.signal()
	return nil
}

// Watch signals on the channel after the list changed. Call stop when done.
func (l *Library) Watch() (changed <-chan struct{}, stop func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	watcher := make(chan struct{}, 1)
	l.watchers[watcher] = struct{}{}
	return watcher, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.watchers, watcher)
	}
}

func (l *Library) signal() {
	for watcher := range l.watchers {
		select {
		case watcher <- struct{}{}:
		default:
		}
	}
}

func (l *Library) path(name string) string {
	return filepath.Join(l.folder, name+suffix)
}

func (l *Library) thumbnailPath(name string) string {
	return filepath.Join(l.folder, name+thumbnailSuffix)
}

func (l *Library) read(name string) ([]byte, error) {
	return readLimited(l.path(name), animation.MaxBytes)
}

// readLimited reads a regular file of at most limit bytes.
func readLimited(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("read animation: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, animation.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read animation: %w", err)
	}
	return data, nil
}

func describe(name string, data []byte, info animation.Info) domain.Animation {
	return domain.Animation{Name: name, Size: int64(len(data)), Frames: info.Frames, Duration: info.Duration}
}
