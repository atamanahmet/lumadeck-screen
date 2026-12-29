// Package adjust changes the colours of pictures on their way to the panel.
package adjust

import (
	"image"
	"math"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

// Display shows a picture.
type Display interface {
	Show(*image.RGBA) error
}

// Filter applies the picture settings and passes the result on. It is not safe for concurrent use.
type Filter struct {
	display  Display
	settings domain.Picture
	table    [256]uint8
	out      *image.RGBA
}

// New returns a filter that changes nothing until Adjust is called.
func New(display Display) *Filter {
	return &Filter{display: display, settings: domain.DefaultPicture()}
}

// Adjust sets the values for the following pictures. They must be valid.
func (f *Filter) Adjust(settings domain.Picture) {
	if settings == f.settings {
		return
	}
	f.settings = settings
	for value := range f.table {
		level := clamp((value-128)*settings.Contrast/domain.Neutral + 128)
		level = clamp(int(level) * settings.Brightness / domain.Neutral)
		curved := math.Pow(float64(level)/255, float64(settings.Gamma)/domain.Neutral)
		f.table[value] = uint8(math.Round(curved * 255))
	}
}

// Show sends a changed copy, the picture itself is not modified.
func (f *Filter) Show(picture *image.RGBA) error {
	if f.settings == domain.DefaultPicture() {
		return f.display.Show(picture)
	}
	bounds := picture.Bounds()
	if f.out == nil || f.out.Bounds() != bounds {
		f.out = image.NewRGBA(bounds)
	}
	saturation := f.settings.Saturation * 256 / domain.Neutral
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		from := picture.Pix[picture.PixOffset(bounds.Min.X, y):][:bounds.Dx()*4]
		to := f.out.Pix[f.out.PixOffset(bounds.Min.X, y):][:bounds.Dx()*4]
		for i := 0; i < len(from); i += 4 {
			r, g, b := from[i], from[i+1], from[i+2]
			if f.settings.Saturation != domain.Neutral {
				r, g, b = saturate(r, g, b, saturation)
			}
			to[i], to[i+1], to[i+2], to[i+3] = f.table[r], f.table[g], f.table[b], from[i+3]
		}
	}
	return f.display.Show(f.out)
}

// saturate moves each channel away from the grey of the pixel, factor 256 changes nothing.
func saturate(r, g, b uint8, factor int) (uint8, uint8, uint8) {
	grey := (77*int(r) + 150*int(g) + 29*int(b)) >> 8
	move := func(channel uint8) uint8 {
		return clamp(grey + (int(channel)-grey)*factor>>8)
	}
	return move(r), move(g), move(b)
}

func clamp(value int) uint8 {
	return uint8(min(max(value, 0), 255))
}
