package cli

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/library"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
	"github.com/atamanahmet/lumadeck-screen/internal/server"
)

type panel struct{}

func (panel) Show(*image.RGBA) error                    { return nil }
func (panel) Adjust(domain.Picture)                     {}
func (panel) View(domain.View, image.Image) *image.RGBA { return nil }
func (panel) Message(string) *image.RGBA                { return nil }

// serve runs a screen service without a player and returns its socket.
func serve(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(folder) })
	store, err := library.Open(filepath.Join(folder, "a"))
	if err != nil {
		t.Fatal(err)
	}
	target := screen.New(screen.Options{
		Display:  panel{},
		Renderer: panel{},
		Load:     func(name string) (screen.Frames, error) { return store.Load(name) },
		Save:     func(domain.Selection) error { return nil },
	})
	if err := target.Start(); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(folder, "s.sock")
	listener, err := server.Listen(socket)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- server.Serve(ctx, listener, target, store) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return socket
}

// noisy is larger than one chunk, so the upload needs several.
func noisy(t *testing.T) []byte {
	t.Helper()
	palette := make(color.Palette, 256)
	for i := range palette {
		palette[i] = color.Gray{uint8(i)}
	}
	g := &gif.GIF{}
	seed := uint32(1)
	for range 5 {
		frame := image.NewPaletted(image.Rect(0, 0, 240, 240), palette)
		for i := range frame.Pix {
			seed = seed*1664525 + 1013904223
			frame.Pix[i] = uint8(seed >> 24)
		}
		g.Image, g.Delay = append(g.Image, frame), append(g.Delay, 10)
	}
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, g); err != nil {
		t.Fatal(err)
	}
	if out.Len() <= library.ChunkSize {
		t.Fatalf("test file is %d bytes, too small for two chunks", out.Len())
	}
	return out.Bytes()
}

func TestRun_AddsUsesAndRemoves(t *testing.T) {
	socket := serve(t)
	file := filepath.Join(t.TempDir(), "Heavy Rain.gif")
	if err := os.WriteFile(file, noisy(t), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"anim", "add", file}, 0, "added heavy-rain"},
		{[]string{"anim", "add", file}, 1, "already_exists"},
		{[]string{"anim", "add", file, "../x"}, 1, "a name takes"},
		{[]string{"anim", "list"}, 0, "heavy-rain  5 frames  0.5 s"},
		{[]string{"anim", "use", "heavy-rain"}, 0, ""},
		{[]string{"status"}, 0, "animation: heavy-rain"},
		{[]string{"mode", "off"}, 0, ""},
		{[]string{"status"}, 0, "showing:   off"},
		{[]string{"mode", "disco"}, 1, "invalid_args"},
		{[]string{"picture", "gamma=130", "saturation=120"}, 0, ""},
		{[]string{"picture", "brightness=80", "fit=fill"}, 0, ""},
		{[]string{"status"}, 0, "picture:   brightness=80 contrast=100 gamma=130 saturation=120 fit=fill"},
		{[]string{"picture", "gamma=999"}, 1, "invalid_args"},
		{[]string{"picture", "fit=zoom"}, 1, "invalid_args"},
		{[]string{"picture", "reset"}, 0, ""},
		{[]string{"status"}, 0, "picture:   brightness=100 contrast=100 gamma=100 saturation=100 fit=fit"},
		{[]string{"anim", "rm", "heavy-rain"}, 0, ""},
		{[]string{"anim", "use", "heavy-rain"}, 1, "not_found"},
	} {
		var out, errOut bytes.Buffer
		code := Run(context.Background(), append([]string{"-socket", socket}, step.args...), "", &out, &errOut)
		if code != step.code || !strings.Contains(out.String()+errOut.String(), step.want) {
			t.Errorf("Run(%v) = %d %q %q, want %d with %q", step.args, code, out.String(), errOut.String(), step.code, step.want)
		}
	}
}

func TestRun_ExplainsUsageAndMissingService(t *testing.T) {
	for _, test := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "usage:"},
		{[]string{"anim", "add"}, 2, "usage:"},
		{[]string{"picture"}, 2, "usage:"},
		{[]string{"picture", "gamma"}, 2, "usage:"},
		{[]string{"picture", "hue=1"}, 2, "usage:"},
		{[]string{"picture", "gamma=1", "gamma=2"}, 2, "usage:"},
		{[]string{"-nope", "status"}, 2, "usage:"},
		{[]string{"status"}, 1, "XDG_RUNTIME_DIR"},
		{[]string{"-socket", "missing.sock", "status"}, 1, "connect to the screen service"},
	} {
		var out, errOut bytes.Buffer
		code := Run(context.Background(), test.args, "", &out, &errOut)
		if code != test.code || !strings.Contains(errOut.String(), test.want) {
			t.Errorf("Run(%v) = %d %q, want %d with %q", test.args, code, errOut.String(), test.code, test.want)
		}
	}
}
