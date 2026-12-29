package animation

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

// Player draws the frames of one animation in order. It is not safe for concurrent use.
type Player struct {
	source        *gif.GIF
	canvas, saved *image.RGBA
	out           *image.RGBA
	// columns and rows give the source pixel of each panel pixel.
	columns, rows [panelSide]int
	next          int
}

// Open decodes an animation that passes Inspect.
func Open(data []byte) (*Player, error) {
	if _, err := Inspect(data); err != nil {
		return nil, err
	}
	source, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	bounds := image.Rect(0, 0, source.Config.Width, source.Config.Height)
	player := &Player{
		source: source,
		canvas: image.NewRGBA(bounds),
		saved:  image.NewRGBA(bounds),
		out:    image.NewRGBA(image.Rect(0, 0, panelSide, panelSide)),
	}
	player.Fit(domain.FitInside)
	return player, nil
}

// Next returns the next 240x240 picture and how long to show it. A zero time means it never changes.
// The picture is reused by the following call.
func (p *Player) Next() (*image.RGBA, time.Duration) {
	i := p.next
	p.next = (i + 1) % len(p.source.Image)
	if i == 0 {
		draw.Draw(p.canvas, p.canvas.Bounds(), image.Black, image.Point{}, draw.Src)
	} else {
		p.dispose(i - 1)
	}
	frame := p.source.Image[i]
	area := frame.Bounds()
	if p.source.Disposal[i] == gif.DisposalPrevious {
		copy(p.saved.Pix, p.canvas.Pix)
	}
	draw.Draw(p.canvas, area, frame, area.Min, draw.Over)
	if len(p.source.Image) == 1 {
		return p.scale(), 0
	}
	return p.scale(), max(time.Duration(p.source.Delay[i])*10*time.Millisecond, minDelay)
}

func (p *Player) dispose(i int) {
	area := p.source.Image[i].Bounds()
	switch p.source.Disposal[i] {
	case gif.DisposalBackground:
		draw.Draw(p.canvas, area, image.Black, image.Point{}, draw.Src)
	case gif.DisposalPrevious:
		draw.Draw(p.canvas, area, p.saved, area.Min, draw.Src)
	}
}
