// Package domain holds what the screen shows. It does no I/O.
package domain

import "time"

// Track is one track of a disc.
type Track struct {
	Title  string
	Artist string
	Length time.Duration
}

// View is the picture content. A Number of 0 means no current track.
type View struct {
	Status      string
	Number      int
	Position    time.Duration
	Volume      int
	Shuffle     bool
	Drive       string
	DiscID      string
	Tracks      []Track
	AlbumArtist string
	Release     string
	HasCover    bool
	// ErrorCode is why playback last stopped, empty when nothing failed.
	ErrorCode string
}

// CoverKey names a cover. The zero value means no cover.
type CoverKey struct {
	DiscID  string
	Release string
}

// NewView returns the view before the first event.
func NewView() View {
	return View{Status: "stopped", Drive: "no_disc"}
}

// Current returns the current track.
func (v View) Current() (Track, bool) {
	if v.Number < 1 || v.Number > len(v.Tracks) {
		return Track{}, false
	}
	return v.Tracks[v.Number-1], true
}

// CoverKey returns the key of the cover of this view.
func (v View) CoverKey() CoverKey {
	if !v.HasCover || v.DiscID == "" || v.Release == "" {
		return CoverKey{}
	}
	return CoverKey{DiscID: v.DiscID, Release: v.Release}
}
