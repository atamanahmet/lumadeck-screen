// Package render draws a view as a 240x240 picture.
package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const (
	// Size is the width and height of a picture.
	Size         = 240
	coverSize    = 140
	maxCoverSide = 2000
	margin       = 8
	barTop       = 201
	barHeight    = 5
	maxRunes     = 100
)

var (
	white  = color.RGBA{255, 255, 255, 255}
	grey   = color.RGBA{150, 150, 150, 255}
	accent = color.RGBA{240, 170, 60, 255}
	black  = color.RGBA{0, 0, 0, 255}
	track  = color.RGBA{60, 60, 60, 255}
)

var driveText = map[string]string{
	"no_disc":       "No disc",
	"reading":       "Reading disc",
	"lost":          "Drive lost",
	"not_answering": "Replug the drive",
}

// label is the text over the picture, empty while all is well and playing.
func label(view domain.View) string {
	switch {
	case view.ErrorCode == "player_unavailable":
		return "Audio player down"
	case view.ErrorCode != "":
		return "Playback error"
	case view.Status == "playing":
		return ""
	}
	return limit(view.Status)
}

// Renderer draws with one font in three sizes. It is not safe for concurrent use.
type Renderer struct {
	big, title, small font.Face
}

// New loads the font. A built-in font is used when the file cannot be read.
func New(fontPath string) (*Renderer, error) {
	parsed, err := load(fontPath)
	if err != nil {
		if parsed, err = opentype.Parse(goregular.TTF); err != nil {
			return nil, fmt.Errorf("parse built-in font: %w", err)
		}
	}
	var r Renderer
	for _, f := range []struct {
		face *font.Face
		size float64
	}{{&r.big, 64}, {&r.title, 20}, {&r.small, 15}} {
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: f.size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil, fmt.Errorf("make font face: %w", err)
		}
		*f.face = face
	}
	return &r, nil
}

func load(path string) (*opentype.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return opentype.Parse(data)
}

// Cover returns the cover scaled to fit, nil when the image cannot be used.
func (r *Renderer) Cover(data []byte) image.Image {
	return r.Scale(bytes.NewReader(data))
}

// Scale reads a picture and scales it to fit, nil when it cannot be used.
// The size is checked before the pixels are decoded.
func (r *Renderer) Scale(picture io.ReadSeeker) image.Image {
	config, _, err := image.DecodeConfig(picture)
	if err != nil || config.Width > maxCoverSide || config.Height > maxCoverSide {
		return nil
	}
	if _, err := picture.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	source, _, err := image.Decode(picture)
	if err != nil {
		return nil
	}
	width, height := config.Width, config.Height
	if longest := max(width, height); longest > coverSize {
		width = max(width*coverSize/longest, 1)
		height = max(height*coverSize/longest, 1)
	}
	scaled := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), source, source.Bounds(), draw.Src, nil)
	return scaled
}

// Message returns a picture with one line of text in the middle.
func (r *Renderer) Message(text string) *image.RGBA {
	picture := blank()
	centre(picture, Size/2, text, r.title, white)
	return picture
}

// View draws the now playing view.
func (r *Renderer) View(view domain.View, cover image.Image) *image.RGBA {
	if text, ok := driveText[view.Drive]; ok && view.Path == "" {
		return r.Message(text)
	}
	picture := blank()
	current, known := view.Current()
	if cover == nil {
		big := "FLAC"
		if view.Path == "" {
			big = fmt.Sprintf("%d/%d", max(view.Number, 1), len(view.Tracks))
		}
		centre(picture, 80, big, r.big, accent)
	} else {
		at := image.Pt((Size-cover.Bounds().Dx())/2, margin)
		draw.Draw(picture, cover.Bounds().Add(at), cover, cover.Bounds().Min, draw.Over)
	}
	title := current.Title
	if !known {
		title = fmt.Sprintf("%d tracks", len(view.Tracks))
	}
	artist := current.Artist
	if artist == "" && view.Path == "" {
		artist = view.AlbumArtist
	}
	centre(picture, 162, title, r.title, white)
	centre(picture, 185, artist, r.small, grey)
	bar(picture, view.Position, current.Length)

	bottom := 212 + r.small.Metrics().Ascent.Ceil()
	times := clock(view.Position)
	if current.Length > 0 {
		times += " / " + clock(current.Length)
	}
	text(picture, margin, bottom, times, r.small, white)
	right := fmt.Sprintf("vol %d", view.Volume)
	if view.Shuffle {
		right = "shuf  " + right
	}
	text(picture, Size-margin-font.MeasureString(r.small, right).Ceil(), bottom, right, r.small, grey)

	if status := label(view); status != "" {
		top := margin + r.small.Metrics().Ascent.Ceil()
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				text(picture, margin+dx, top+dy, status, r.small, black)
			}
		}
		text(picture, margin, top, status, r.small, accent)
	}
	return picture
}

func blank() *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, Size, Size))
	fill(picture, picture.Bounds(), black)
	return picture
}

func fill(picture *image.RGBA, area image.Rectangle, c color.RGBA) {
	draw.Draw(picture, area, image.NewUniform(c), image.Point{}, draw.Src)
}

// limit cuts text that is far wider than the panel, so measuring stays cheap.
func limit(s string) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}

func text(picture *image.RGBA, x, baseline int, s string, face font.Face, c color.RGBA) {
	drawer := font.Drawer{Dst: picture, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, baseline)}
	drawer.DrawString(s)
}

func centre(picture *image.RGBA, middle int, s string, face font.Face, c color.RGBA) {
	s = fit(s, face, Size-2*margin)
	metrics := face.Metrics()
	baseline := middle + (metrics.Ascent-metrics.Descent).Round()/2
	text(picture, (Size-font.MeasureString(face, s).Ceil())/2, baseline, s, face, c)
}

func fit(s string, face font.Face, width int) string {
	s = limit(s)
	if font.MeasureString(face, s).Ceil() <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && font.MeasureString(face, string(runes)+"...").Ceil() > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "..."
}

func bar(picture *image.RGBA, position, length time.Duration) {
	area := image.Rect(margin, barTop, Size-margin, barTop+barHeight)
	fill(picture, area, track)
	if length <= 0 || position <= 0 {
		return
	}
	done := float64(min(position, length)) / float64(length)
	area.Max.X = margin + int(done*float64(area.Dx())+0.5)
	fill(picture, area, accent)
}

func clock(d time.Duration) string {
	seconds := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
