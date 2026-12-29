package animation

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"slices"
)

// Thumbnail returns the first frame as a single frame GIF on a black canvas. The canvas has the
// logical size, scaled down to fit 240x240 when larger.
func (p *Player) Thumbnail() ([]byte, error) {
	frame := p.source.Image[0]
	palette := slices.Clone(frame.Palette)
	for i, c := range palette {
		if _, _, _, alpha := c.RGBA(); alpha == 0 {
			palette[i] = color.Black
		}
	}
	if len(palette) < 256 {
		palette = append(palette, color.Black)
	}
	width, height := p.source.Config.Width, p.source.Config.Height
	smallWidth, smallHeight := width, height
	if max(width, height) > panelSide {
		smallWidth, smallHeight = inside(width, height)
	}
	canvas := image.NewPaletted(image.Rect(0, 0, smallWidth, smallHeight), palette)
	background := uint8(palette.Index(color.Black))
	area := frame.Bounds()
	for y := range smallHeight {
		for x := range smallWidth {
			index := background
			if at := image.Pt(sample(x, width, smallWidth), sample(y, height, smallHeight)); at.In(area) {
				index = frame.ColorIndexAt(at.X, at.Y)
			}
			canvas.SetColorIndex(x, y, index)
		}
	}
	var out bytes.Buffer
	if err := gif.Encode(&out, canvas, nil); err != nil {
		return nil, fmt.Errorf("encode thumbnail: %w", err)
	}
	return out.Bytes(), nil
}
