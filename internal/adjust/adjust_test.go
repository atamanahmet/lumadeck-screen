package adjust

import (
	"image"
	"image/color"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type panel struct{ shown *image.RGBA }

func (p *panel) Show(picture *image.RGBA) error {
	p.shown = picture
	return nil
}

func TestFilter_ChangesColours(t *testing.T) {
	in := color.RGBA{200, 100, 50, 255}
	for _, test := range []struct {
		name     string
		settings domain.Picture
		want     color.RGBA
	}{
		{"neutral", domain.Picture{Brightness: 100, Contrast: 100, Gamma: 100, Saturation: 100}, in},
		{"half brightness", domain.Picture{Brightness: 50, Contrast: 100, Gamma: 100, Saturation: 100}, color.RGBA{100, 50, 25, 255}},
		{"brightness clamps", domain.Picture{Brightness: 150, Contrast: 100, Gamma: 100, Saturation: 100}, color.RGBA{255, 150, 75, 255}},
		{"double contrast", domain.Picture{Brightness: 100, Contrast: 200, Gamma: 100, Saturation: 100}, color.RGBA{255, 72, 0, 255}},
		{"gamma darkens", domain.Picture{Brightness: 100, Contrast: 100, Gamma: 200, Saturation: 100}, color.RGBA{157, 39, 10, 255}},
		{"no saturation", domain.Picture{Brightness: 100, Contrast: 100, Gamma: 100, Saturation: 0}, color.RGBA{124, 124, 124, 255}},
		{"double saturation", domain.Picture{Brightness: 100, Contrast: 100, Gamma: 100, Saturation: 200}, color.RGBA{255, 76, 0, 255}},
	} {
		source := image.NewRGBA(image.Rect(0, 0, 1, 1))
		source.SetRGBA(0, 0, in)
		out := &panel{}
		filter := New(out)
		filter.Adjust(test.settings)
		if err := filter.Show(source); err != nil {
			t.Fatal(err)
		}
		if got := out.shown.RGBAAt(0, 0); got != test.want {
			t.Errorf("%s: %v became %v, want %v", test.name, in, got, test.want)
		}
		if got := source.RGBAAt(0, 0); got != in {
			t.Errorf("%s: source changed to %v", test.name, got)
		}
	}
}
