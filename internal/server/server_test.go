package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/library"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
)

type panel struct{}

func (panel) Show(*image.RGBA) error                    { return nil }
func (panel) Adjust(domain.Picture)                     {}
func (panel) View(domain.View, image.Image) *image.RGBA { return nil }
func (panel) Message(string) *image.RGBA                { return nil }

func socketPath(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "ld")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(folder) })
	return filepath.Join(folder, "s.sock")
}

// start serves a screen without a player and returns a connected client.
func start(t *testing.T) (net.Conn, *bufio.Reader) {
	t.Helper()
	store, err := library.Open(t.TempDir())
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
	path := socketPath(t)
	listener, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- Serve(ctx, listener, target, store) }()
	connection, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		connection.Close()
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return connection, bufio.NewReader(connection)
}

func exchange(t *testing.T, connection net.Conn, reader *bufio.Reader, request string, want ...string) {
	t.Helper()
	if _, err := connection.Write([]byte(request + "\n")); err != nil {
		t.Fatal(err)
	}
	for _, part := range want {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(line, part) {
			t.Errorf("request %s\ngot %swant %s", request, line, part)
		}
	}
}

func TestServe_AnswersAndSendsEvents(t *testing.T) {
	connection, reader := start(t)
	exchange(t, connection, reader, `{"v":1,"id":"1","cmd":"subscribe","args":{"topics":["screen"]}}`, `"id":"1","ok":true`, `"event":"screen","data":{"mode":"auto","showing":"idle","animation":null,"player":"disabled","error":null,"picture":{"brightness":100,"contrast":100,"gamma":100,"saturation":100,"fit":"fit"}}`)
	exchange(t, connection, reader, `{"v":1,"id":"2","cmd":"screen.set_mode","args":{"mode":"off"}}`)
	got := ""
	for range 2 {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		got += line
	}
	for _, part := range []string{`"id":"2","ok":true`, `"event":"screen","data":{"mode":"off","showing":"off"`} {
		if !strings.Contains(got, part) {
			t.Errorf("got %swant %s", got, part)
		}
	}
}

func TestServe_SetsPicture(t *testing.T) {
	connection, reader := start(t)
	exchange(t, connection, reader, `{"v":1,"id":"1","cmd":"screen.set_picture","args":{"brightness":80,"contrast":120,"gamma":130,"saturation":0}}`,
		`"picture":{"brightness":80,"contrast":120,"gamma":130,"saturation":0,"fit":"fit"}`)
	four := `"brightness":100,"contrast":100,"gamma":100,"saturation":100`
	exchange(t, connection, reader, `{"v":1,"id":"2","cmd":"screen.set_picture","args":{`+four+`,"fit":"fill"}}`, `"fit":"fill"`)
	exchange(t, connection, reader, `{"v":1,"id":"3","cmd":"screen.set_picture","args":{`+four+`}}`, `"fit":"fill"`)
	exchange(t, connection, reader, `{"v":1,"id":"4","cmd":"screen.set_picture","args":{`+four+`,"fit":"zoom"}}`, `"code":"invalid_args"`)
}

func TestServe_IgnoresUnknownTopics(t *testing.T) {
	connection, reader := start(t)
	exchange(t, connection, reader, `{"v":1,"id":"1","cmd":"subscribe","args":{"topics":["x","screen"]}}`, `"id":"1","ok":true`, `"event":"screen"`)
	exchange(t, connection, reader, `{"v":1,"id":"2","cmd":"subscribe","args":{"topics":["x"]}}`, `"id":"2","ok":true`)
	exchange(t, connection, reader, `{"v":1,"id":"3","cmd":"screen.state"}`, `"id":"3","ok":true`)
}

func TestServe_RefusesBadRequests(t *testing.T) {
	connection, reader := start(t)
	for request, want := range map[string]string{
		`junk`:                               `"id":null,"ok":false,"error":{"code":"bad_request"`,
		`{"v":2,"id":"1","cmd":"hello"}`:     `"code":"unsupported_version"`,
		`{"v":1,"id":"2","cmd":"anim.play"}`: `"code":"unknown_command"`,
		`{"v":1,"id":"3","cmd":"subscribe","args":{"topics":"screen"}}`:                                                                  `"code":"invalid_args"`,
		`{"v":1,"id":"6","cmd":"screen.set_picture","args":{"brightness":100,"contrast":100,"gamma":100}}`:                               `"code":"invalid_args"`,
		`{"v":1,"id":"7","cmd":"screen.set_picture","args":{"brightness":9,"contrast":100,"gamma":100,"saturation":100,"fit":"fit"}}`:    `"code":"invalid_args"`,
		`{"v":1,"id":"8","cmd":"screen.set_picture","args":{"brightness":99.5,"contrast":100,"gamma":100,"saturation":100,"fit":"fit"}}`: `"code":"invalid_args"`,
		`{"v":1,"id":"4","cmd":"screen.set_mode","args":{"mode":"disco"}}`:                                                               `"code":"invalid_args"`,
		`{"v":1,"id":"5","cmd":"screen.set_mode","args":{"mode":"now_playing"}}`:                                                         `"code":"unavailable"`,
	} {
		exchange(t, connection, reader, request, want)
	}
	exchange(t, connection, reader, strings.Repeat("x", control.MaxLine+1), `"message":"line too long"`)
}

func TestServe_InstallsSelectsAndRemoves(t *testing.T) {
	connection, reader := start(t)
	var out bytes.Buffer
	if err := gif.Encode(&out, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black}), nil); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(out.Bytes())
	data := base64.StdEncoding.EncodeToString(out.Bytes())
	exchange(t, connection, reader, fmt.Sprintf(`{"v":1,"id":"1","cmd":"anim.upload_begin","args":{"name":"dot","size":%d,"sha256":"%x"}}`, out.Len(), sum), `"upload":"1"`)
	exchange(t, connection, reader, `{"v":1,"id":"2","cmd":"anim.upload_chunk","args":{"upload":"1","offset":0,"data":"`+data+`"}}`, fmt.Sprintf(`"received":%d`, out.Len()))
	exchange(t, connection, reader, `{"v":1,"id":"3","cmd":"anim.upload_end","args":{"upload":"1"}}`, `"name":"dot"`)
	exchange(t, connection, reader, `{"v":1,"id":"4","cmd":"anim.list"}`, `"animations":[{"name":"dot"`)
	exchange(t, connection, reader, `{"v":1,"id":"5","cmd":"anim.select","args":{"name":"dot"}}`, `"showing":"animation","animation":"dot"`)
	exchange(t, connection, reader, `{"v":1,"id":"t","cmd":"anim.thumbnail","args":{"name":"dot"}}`, `"id":"t","ok":true,"result":{"data":"R0lGOD`)
	exchange(t, connection, reader, `{"v":1,"id":"`+strings.Repeat("<", 50000)+`","cmd":"anim.thumbnail","args":{"name":"dot"}}`, `"id":null,"ok":false,"error":{"code":"bad_request","message":"id is too long"}`)
	exchange(t, connection, reader, `{"v":1,"id":"6","cmd":"anim.remove","args":{"name":"dot"}}`, `"ok":true`)
	exchange(t, connection, reader, `{"v":1,"id":"7","cmd":"screen.state"}`, `"showing":"idle","animation":null`)
	exchange(t, connection, reader, `{"v":1,"id":"8","cmd":"anim.select","args":{"name":"dot"}}`, `"code":"not_found"`)
	exchange(t, connection, reader, `{"v":1,"id":"9","cmd":"anim.thumbnail","args":{"name":"dot"}}`, `"code":"not_found"`)
}

func TestListen_KeepsOtherFilesAndLiveSockets(t *testing.T) {
	path := socketPath(t)
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(path); err == nil {
		t.Fatal("Listen() replaced a regular file")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatalf("file is %q, %v", data, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	first, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if second, err := Listen(path); err == nil {
		second.Close()
		t.Error("Listen() took over a live socket")
	}
}
