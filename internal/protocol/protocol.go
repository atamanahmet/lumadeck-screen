// Package protocol reads and writes the player messages, version 1.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const (
	version = 1
	// MaxLine is the longest line a client must accept.
	MaxLine = 256 * 1024
	maxTime = 100 * time.Hour
)

// ErrProtocol means the player sent something this client cannot use.
var ErrProtocol = errors.New("protocol error")

// Message is a reply or an event line.
type Message struct {
	V      int             `json:"v"`
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
}

// Request returns a request line.
func Request(id, cmd string) ([]byte, error) {
	line, err := json.Marshal(struct {
		V   int    `json:"v"`
		ID  string `json:"id"`
		Cmd string `json:"cmd"`
	}{version, id, cmd})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	return append(line, '\n'), nil
}

// Decode reads one line.
func Decode(line []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(line, &m); err != nil {
		return Message{}, fmt.Errorf("%w: line is not a message: %v", ErrProtocol, err)
	}
	if m.V != version {
		return Message{}, fmt.Errorf("%w: not a version 1 message", ErrProtocol)
	}
	return m, nil
}

// Apply returns the view after an event. Unknown events change nothing.
func Apply(view domain.View, m Message) (domain.View, error) {
	switch m.Event {
	case "state":
		return state(view, m.Data)
	case "position":
		return position(view, m.Data)
	case "disc":
		return disc(view, m.Data)
	}
	return view, nil
}

// Cover returns the image of a disc.cover reply, nil when there is none.
func Cover(m Message) ([]byte, error) {
	if !m.OK {
		return nil, nil
	}
	var result struct {
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal(m.Result, &result); err != nil || result.Data == nil {
		return nil, fmt.Errorf("%w: bad cover reply", ErrProtocol)
	}
	return result.Data, nil
}

func state(view domain.View, data []byte) (domain.View, error) {
	var s struct {
		Status     *string `json:"status"`
		Track      *int    `json:"track"`
		PositionMS *int64  `json:"position_ms"`
		Volume     *int    `json:"volume"`
		Shuffle    *bool   `json:"shuffle"`
		Drive      *string `json:"drive"`
		Error      *struct {
			Code string `json:"code"`
		} `json:"error"`
		Path *string `json:"path"`
		Song *struct {
			Title    *string `json:"title"`
			Artist   string  `json:"artist"`
			LengthMS int64   `json:"length_ms"`
		} `json:"song"`
	}
	err := json.Unmarshal(data, &s)
	if err != nil || s.Status == nil || s.PositionMS == nil || s.Volume == nil || s.Shuffle == nil || s.Drive == nil || (s.Song != nil && s.Song.Title == nil) {
		return view, fmt.Errorf("%w: bad state data", ErrProtocol)
	}
	view.Status = *s.Status
	view.Number = 0
	if s.Track != nil {
		view.Number = *s.Track
	}
	view.Position = milliseconds(*s.PositionMS)
	view.Volume = *s.Volume
	view.Shuffle = *s.Shuffle
	view.Drive = *s.Drive
	view.ErrorCode = ""
	if s.Error != nil {
		view.ErrorCode = s.Error.Code
	}
	view.Path, view.Song = "", domain.Track{}
	if s.Path != nil && *s.Path != "" {
		view.Path = *s.Path
		name := path.Base(view.Path)
		view.Song.Title = strings.TrimSuffix(name, path.Ext(name))
		if s.Song != nil {
			view.Song = domain.Track{Title: *s.Song.Title, Artist: s.Song.Artist, Length: milliseconds(s.Song.LengthMS)}
		}
	}
	return view, nil
}

func position(view domain.View, data []byte) (domain.View, error) {
	var p struct {
		Track      *int   `json:"track"`
		PositionMS *int64 `json:"position_ms"`
		Path       string `json:"path"`
	}
	if err := json.Unmarshal(data, &p); err != nil || (p.Track == nil && p.Path == "") || p.PositionMS == nil {
		return view, fmt.Errorf("%w: bad position data", ErrProtocol)
	}
	current := p.Path == view.Path
	if p.Track != nil {
		current = *p.Track == view.Number
	}
	if current {
		view.Position = milliseconds(*p.PositionMS)
	}
	return view, nil
}

func disc(view domain.View, data []byte) (domain.View, error) {
	var d struct {
		DiscID string `json:"disc_id"`
		Tracks *[]struct {
			Title    *string `json:"title"`
			Artist   string  `json:"artist"`
			LengthMS *int64  `json:"length_ms"`
		} `json:"tracks"`
		Album struct {
			Release string `json:"release"`
			Artist  string `json:"artist"`
		} `json:"album"`
		HasCover bool `json:"has_cover"`
	}
	bad := fmt.Errorf("%w: bad disc data", ErrProtocol)
	if err := json.Unmarshal(data, &d); err != nil || d.Tracks == nil {
		return view, bad
	}
	tracks := make([]domain.Track, 0, len(*d.Tracks))
	for _, t := range *d.Tracks {
		if t.Title == nil || t.LengthMS == nil {
			return view, bad
		}
		tracks = append(tracks, domain.Track{Title: *t.Title, Artist: t.Artist, Length: milliseconds(*t.LengthMS)})
	}
	view.DiscID = d.DiscID
	view.Tracks = tracks
	view.AlbumArtist = d.Album.Artist
	view.Release = d.Album.Release
	view.HasCover = d.HasCover
	return view, nil
}

// milliseconds keeps a time from the player within 0 to maxTime.
func milliseconds(ms int64) time.Duration {
	return time.Duration(min(max(ms, 0), maxTime.Milliseconds())) * time.Millisecond
}
