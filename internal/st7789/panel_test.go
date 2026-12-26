package st7789

import (
	"image"
	"image/color"
	"reflect"
	"testing"
)

type spi struct{ writes [][]byte }

func (s *spi) Write(b []byte) (int, error) {
	s.writes = append(s.writes, append([]byte(nil), b...))
	return len(b), nil
}

type pin struct{}

func (pin) Set(bool) error { return nil }

func TestPanel_SendsOnlyTheChangedBox(t *testing.T) {
	out := &spi{}
	panel := New(out, pin{}, pin{}, nil, 0)
	picture := image.NewRGBA(image.Rect(0, 0, 240, 240))
	show := func() {
		t.Helper()
		if err := panel.Show(picture); err != nil {
			t.Fatal(err)
		}
	}
	show()
	if got := len(out.writes[len(out.writes)-1]); got != 240*240*3 {
		t.Fatalf("first frame is %d bytes, want %d", got, 240*240*3)
	}
	out.writes = nil
	show()
	if out.writes != nil {
		t.Fatalf("same picture wrote %v, want nothing", out.writes)
	}
	picture.Set(10, 20, color.RGBA{255, 0, 0, 255})
	show()
	want := [][]byte{{0x2A}, {0, 10, 0, 10}, {0x2B}, {0, 20, 0, 20}, {0x2C}, {255, 0, 0}}
	if !reflect.DeepEqual(out.writes, want) {
		t.Errorf("wrote %v, want %v", out.writes, want)
	}
}

func TestPanel_RotatesClockwise(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 240, 240))
	picture.Set(0, 0, color.RGBA{255, 0, 0, 255})
	for rotation, want := range map[int]image.Point{90: {239, 0}, 180: {239, 239}, 270: {0, 239}} {
		frame := New(nil, pin{}, pin{}, nil, rotation).pack(picture)
		if frame[want.Y*stride+want.X*3] != 255 {
			t.Errorf("rotation %d: top left pixel is not at %v", rotation, want)
		}
	}
}
