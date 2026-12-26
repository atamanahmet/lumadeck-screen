package animation

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"
)

var palette = color.Palette{color.Transparent, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}}

func dot(x, y int, index uint8) *image.Paletted {
	frame := image.NewPaletted(image.Rect(x, y, x+1, y+1), palette)
	frame.Pix[0] = index
	return frame
}

func encode(t testing.TB, width int, disposal byte, frames ...*image.Paletted) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{Width: width, Height: 2, ColorModel: palette}}
	for _, frame := range frames {
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 10)
		g.Disposal = append(g.Disposal, disposal)
	}
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, g); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestInspect_CountsFramesAndTime(t *testing.T) {
	info, err := Inspect(encode(t, 2, gif.DisposalNone, dot(0, 0, 1), dot(1, 0, 2)))
	if err != nil || info.Frames != 2 || info.Duration != 200*time.Millisecond {
		t.Errorf("Inspect() = %+v, %v", info, err)
	}
}

func TestInspect_RefusesBadFiles(t *testing.T) {
	good := encode(t, 2, gif.DisposalNone, dot(0, 0, 1))
	many := make([]*image.Paletted, maxFrames+1)
	for i := range many {
		many[i] = dot(0, 0, 1)
	}
	plainText := append(append([]byte{}, good[:len(good)-1]...), 0x21, 0x01, 0x00, 0x3B)
	for name, data := range map[string][]byte{
		"text":            []byte("hello"),
		"cut off":         good[:len(good)-3],
		"too wide":        encode(t, 241, gif.DisposalNone, dot(0, 0, 1)),
		"too many frames": encode(t, 2, gif.DisposalNone, many...),
		"plain text":      plainText,
		"too large":       append(append([]byte{}, good...), make([]byte, MaxBytes)...),
	} {
		if _, err := Inspect(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("Inspect(%s) = %v, want %v", name, err, ErrInvalid)
		}
	}
}

func TestPlayer_CentresDisposesAndLoops(t *testing.T) {
	for _, test := range []struct {
		disposal byte
		kept     bool
	}{{gif.DisposalNone, true}, {gif.DisposalBackground, false}, {gif.DisposalPrevious, false}} {
		player, err := Open(encode(t, 2, test.disposal, dot(0, 0, 1), dot(1, 0, 2)))
		if err != nil {
			t.Fatal(err)
		}
		first, delay := player.Next()
		if got := first.RGBAAt(119, 119); got.R != 255 || delay != 100*time.Millisecond {
			t.Fatalf("first frame %v for %v", got, delay)
		}
		second, _ := player.Next()
		if got := second.RGBAAt(119, 119).R == 255; got != test.kept || second.RGBAAt(120, 119).G != 255 {
			t.Errorf("disposal %d: first dot kept %v, want %v", test.disposal, got, test.kept)
		}
		if again, _ := player.Next(); again.RGBAAt(120, 119).G != 0 {
			t.Errorf("disposal %d: loop did not start on a clean picture", test.disposal)
		}
	}
}

func TestPlayer_OneFrameNeverChanges(t *testing.T) {
	player, err := Open(encode(t, 2, gif.DisposalNone, dot(0, 0, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, delay := player.Next(); delay != 0 {
		t.Errorf("delay %v, want 0", delay)
	}
}

func FuzzOpen(f *testing.F) {
	f.Add(encode(f, 2, gif.DisposalPrevious, dot(0, 0, 1), dot(1, 0, 2)))
	f.Fuzz(func(t *testing.T, data []byte) {
		player, err := Open(data)
		if err != nil {
			return
		}
		if got := len(player.source.Image); got > maxFrames {
			t.Fatalf("decoded %d frames", got)
		}
		for range 3 {
			player.Next()
		}
	})
}
