package animation

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"slices"
)

// Thumbnail returns the first frame as a single frame GIF, on a black canvas of the logical size.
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
	canvas := image.NewPaletted(image.Rect(0, 0, p.source.Config.Width, p.source.Config.Height), palette)
	black := uint8(palette.Index(color.Black))
	for i := range canvas.Pix {
		canvas.Pix[i] = black
	}
	area := frame.Bounds()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			canvas.SetColorIndex(x, y, frame.ColorIndexAt(x, y))
		}
	}
	var out bytes.Buffer
	if err := gif.Encode(&out, canvas, nil); err != nil {
		return nil, fmt.Errorf("encode thumbnail: %w", err)
	}
	return out.Bytes(), nil
}
