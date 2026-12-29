package animation

import (
	"image"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

var black = [4]byte{0, 0, 0, 255}

// sample is the nearest source index of target index i, when from pixels become to pixels.
func sample(i, from, to int) int {
	return (2*i + 1) * from / (2 * to)
}

// inside is the largest size of the same shape that fits the panel.
func inside(width, height int) (int, int) {
	longest := max(width, height)
	return max((width*panelSide+longest/2)/longest, 1), max((height*panelSide+longest/2)/longest, 1)
}

// axis fills the table of one direction. The source pixels from start appear at offset over length,
// the rest of the panel is -1.
func axis(table *[panelSide]int, offset, length, start, source int) {
	for i := range table {
		table[i] = -1
		if i >= offset && i < offset+length {
			table[i] = start + sample(i-offset, source, length)
		}
	}
}

// Fit changes how the animation is scaled and returns the current picture scaled that way.
// The picture is reused by the following calls.
func (p *Player) Fit(fit domain.Fit) *image.RGBA {
	width, height := p.source.Config.Width, p.source.Config.Height
	switch fit {
	case domain.FitStretch:
		axis(&p.columns, 0, panelSide, 0, width)
		axis(&p.rows, 0, panelSide, 0, height)
	case domain.FitFill:
		side := min(width, height)
		axis(&p.columns, 0, panelSide, (width-side)/2, side)
		axis(&p.rows, 0, panelSide, (height-side)/2, side)
	default:
		shownWidth, shownHeight := inside(width, height)
		axis(&p.columns, (panelSide-shownWidth)/2, shownWidth, 0, width)
		axis(&p.rows, (panelSide-shownHeight)/2, shownHeight, 0, height)
	}
	return p.scale()
}

func (p *Player) scale() *image.RGBA {
	for y, sourceY := range p.rows {
		row := p.out.Pix[y*p.out.Stride:]
		for x, sourceX := range p.columns {
			pixel := black
			if sourceX >= 0 && sourceY >= 0 {
				pixel = [4]byte(p.canvas.Pix[sourceY*p.canvas.Stride+sourceX*4:])
			}
			*(*[4]byte)(row[x*4:]) = pixel
		}
	}
	return p.out
}
