package server

import (
	"bufio"
	"context"
	"image"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
)

type panel struct{}

func (panel) Show(*image.RGBA) error                    { return nil }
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
	target := screen.New(screen.Options{Display: panel{}, Renderer: panel{}, Save: func(domain.Mode) error { return nil }})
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
	go func() { done <- Serve(ctx, listener, target) }()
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
	exchange(t, connection, reader, `{"v":1,"id":"1","cmd":"subscribe"}`, `"id":"1","ok":true`, `"event":"screen","data":{"mode":"auto","showing":"idle","animation":null,"player":"disabled","error":null}`)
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

func TestServe_RefusesBadRequests(t *testing.T) {
	connection, reader := start(t)
	for request, want := range map[string]string{
		`junk`:                               `"id":null,"ok":false,"error":{"code":"bad_request"`,
		`{"v":2,"id":"1","cmd":"hello"}`:     `"code":"unsupported_version"`,
		`{"v":1,"id":"2","cmd":"anim.list"}`: `"code":"unknown_command"`,
		`{"v":1,"id":"3","cmd":"subscribe","args":{"topics":["x"]}}`:             `"code":"invalid_args"`,
		`{"v":1,"id":"4","cmd":"screen.set_mode","args":{"mode":"disco"}}`:       `"code":"invalid_args"`,
		`{"v":1,"id":"5","cmd":"screen.set_mode","args":{"mode":"now_playing"}}`: `"code":"unavailable"`,
	} {
		exchange(t, connection, reader, request, want)
	}
	exchange(t, connection, reader, strings.Repeat("x", control.MaxLine+1), `"message":"line too long"`)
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
