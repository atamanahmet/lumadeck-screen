package animation

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func thumbnailOf(t *testing.T, source *gif.GIF) image.Image {
	t.Helper()
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, source); err != nil {
		t.Fatal(err)
	}
	player, err := Open(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	data, err := player.Thumbnail()
	if err != nil {
		t.Fatal(err)
	}
	thumbnail, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(thumbnail.Image) != 1 {
		t.Fatalf("thumbnail has %d frames", len(thumbnail.Image))
	}
	return thumbnail.Image[0]
}

func TestThumbnail_DrawsFirstFrameOnBlack(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	palette := color.Palette{color.RGBA{}, red, blue}
	first := image.NewPaletted(image.Rect(1, 1, 3, 2), palette)
	first.SetColorIndex(1, 1, 1)
	second := image.NewPaletted(image.Rect(0, 0, 4, 3), palette)
	for i := range second.Pix {
		second.Pix[i] = 2
	}
	got := thumbnailOf(t, &gif.GIF{
		Image:  []*image.Paletted{first, second},
		Delay:  []int{10, 10},
		Config: image.Config{ColorModel: palette, Width: 4, Height: 3},
	})
	if got.Bounds() != image.Rect(0, 0, 4, 3) {
		t.Fatalf("bounds = %v", got.Bounds())
	}
	for y := range 3 {
		for x := range 4 {
			want := color.RGBA{0, 0, 0, 255}
			if x == 1 && y == 1 {
				want = red
			}
			if c := color.RGBAModel.Convert(got.At(x, y)); c != want {
				t.Errorf("pixel %d,%d = %v, want %v", x, y, c, want)
			}
		}
	}
}
