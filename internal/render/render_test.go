package render

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

func encoded(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func lit(picture *image.RGBA) bool {
	for i := 0; i < len(picture.Pix); i += 4 {
		if picture.Pix[i] != 0 {
			return true
		}
	}
	return false
}

func TestRenderer_DrawsEveryState(t *testing.T) {
	r, err := New("missing.ttf")
	if err != nil {
		t.Fatal(err)
	}
	tracks := []domain.Track{{Title: "A very long title that does not fit on one line of the panel"}}
	for _, view := range []domain.View{
		domain.NewView(),
		{Status: "playing", Drive: "ready", Number: 1, Tracks: tracks},
		{Status: "stopped", Drive: "ready", Tracks: tracks},
		{Status: "playing", Drive: "ready", Number: 2},
		{Status: "stopped", Drive: "lost"},
	} {
		if picture := r.View(view, nil); picture.Bounds() != image.Rect(0, 0, Size, Size) || !lit(picture) {
			t.Errorf("View(%+v) is empty or the wrong size", view)
		}
	}
}

func TestRenderer_ShowsPlaybackError(t *testing.T) {
	r, err := New("missing.ttf")
	if err != nil {
		t.Fatal(err)
	}
	view := domain.View{Status: "stopped", Drive: "ready"}
	plain := r.View(view, nil)
	view.ErrorCode = "internal"
	if bytes.Equal(plain.Pix, r.View(view, nil).Pix) {
		t.Error("a playback error does not change the picture")
	}
}

func TestRenderer_ShowsAFileWithoutADisc(t *testing.T) {
	r, err := New("missing.ttf")
	if err != nil {
		t.Fatal(err)
	}
	view := domain.View{Status: "playing", Drive: "no_disc", Path: "Album/01.flac", Song: domain.Track{Title: "Song"}}
	if bytes.Equal(r.View(view, nil).Pix, r.Message("No disc").Pix) {
		t.Error("a playing file is hidden by the drive state")
	}
}

func FuzzRenderer_Cover(f *testing.F) {
	r, err := New("missing.ttf")
	if err != nil {
		f.Fatal(err)
	}
	var seed bytes.Buffer
	if err := png.Encode(&seed, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		f.Fatal(err)
	}
	f.Add(seed.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		r.Cover(data)
	})
}

func TestRenderer_DrawsHugeText(t *testing.T) {
	r, err := New("missing.ttf")
	if err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("i", 200_000)
	view := domain.View{Status: huge, Drive: "ready", Number: 1, Tracks: []domain.Track{{Title: huge, Artist: huge}}}
	start := time.Now()
	r.View(view, nil)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("View of huge text took %v", took)
	}
}

func TestRenderer_CoverIsScaledOrRefused(t *testing.T) {
	r, err := New("missing.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Cover(encoded(t, 500, 250)); got == nil || got.Bounds() != image.Rect(0, 0, 140, 70) {
		t.Errorf("Cover(500x250) = %v, want 140x70", got)
	}
	for _, data := range [][]byte{[]byte("not an image"), encoded(t, 2001, 10)} {
		if got := r.Cover(data); got != nil {
			t.Errorf("Cover(%.20q) = %v, want nil", data, got.Bounds())
		}
	}
}
