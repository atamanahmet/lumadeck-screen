package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/animation"
	"github.com/atamanahmet/lumadeck-screen/internal/atomicfile"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const (
	// ChunkSize is the most bytes of one chunk.
	ChunkSize  = 128 << 10
	uploadFile = ".upload"
	idleLimit  = time.Minute
)

// Upload is a file on its way in. The data is held in memory until it is complete.
type Upload struct {
	// ID names the upload for the client.
	ID      string
	library *Library
	name    string
	sum     string
	size    int
	data    bytes.Buffer
	idle    *time.Timer
}

// Begin starts an upload. Only one can run at a time.
func (l *Library) Begin(name string, size int64, sum string) (*Upload, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := hex.DecodeString(sum)
	switch {
	case !validName.MatchString(name) || size <= 0 || err != nil || len(raw) != sha256.Size:
		return nil, ErrUpload
	case size > animation.MaxBytes:
		return nil, ErrTooLarge
	case l.upload != nil:
		return nil, ErrBusy
	}
	if _, ok := l.installed[name]; ok {
		return nil, ErrExists
	}
	total := size
	for _, a := range l.installed {
		total += a.Size
	}
	if len(l.installed) >= maxFiles || total > maxTotal {
		return nil, ErrNoSpace
	}
	l.uploads++
	u := &Upload{ID: strconv.Itoa(l.uploads), library: l, name: name, sum: strings.ToLower(sum), size: int(size)}
	u.idle = time.AfterFunc(idleLimit, u.Abort)
	l.upload = u
	return u, nil
}

// Add takes the next chunk and returns the bytes received so far.
func (u *Upload) Add(offset int64, chunk []byte) (int64, error) {
	l := u.library
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.upload != u {
		return 0, ErrNotFound
	}
	if offset != int64(u.data.Len()) || len(chunk) == 0 || len(chunk) > ChunkSize || len(chunk) > u.size-u.data.Len() {
		return 0, ErrUpload
	}
	u.data.Write(chunk)
	u.idle.Reset(idleLimit)
	return int64(u.data.Len()), nil
}

// Finish checks the file and installs it. The upload ends either way.
func (u *Upload) Finish() (domain.Animation, error) {
	l := u.library
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.upload != u {
		return domain.Animation{}, ErrNotFound
	}
	u.end()
	data := u.data.Bytes()
	if sum := sha256.Sum256(data); len(data) != u.size || hex.EncodeToString(sum[:]) != u.sum {
		return domain.Animation{}, ErrUpload
	}
	player, err := animation.Open(data)
	if err != nil {
		return domain.Animation{}, err
	}
	info, err := animation.Inspect(data)
	if err != nil {
		return domain.Animation{}, err
	}
	thumbnail, err := player.Thumbnail()
	if err != nil {
		return domain.Animation{}, err
	}
	if err := l.save(u.name, data, thumbnail); err != nil {
		return domain.Animation{}, fmt.Errorf("install animation: %w", err)
	}
	installed := describe(u.name, data, info)
	l.installed[u.name] = installed
	l.signal()
	return installed, nil
}

// save writes the thumbnail, then the animation. A failed install leaves no thumbnail.
func (l *Library) save(name string, data, thumbnail []byte) error {
	temporary := filepath.Join(l.folder, uploadFile)
	if err := atomicfile.Write(temporary, l.thumbnailPath(name), thumbnail); err != nil {
		return err
	}
	if err := atomicfile.Write(temporary, l.path(name), data); err != nil {
		return errors.Join(err, os.Remove(l.thumbnailPath(name)))
	}
	return nil
}

// Abort drops the upload when it is still running.
func (u *Upload) Abort() {
	u.library.mu.Lock()
	defer u.library.mu.Unlock()
	if u.library.upload == u {
		u.end()
	}
}

func (u *Upload) end() {
	u.idle.Stop()
	u.library.upload = nil
}
