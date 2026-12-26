package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/animation"
)

func picture(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := gif.Encode(&out, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black}), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func sum(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func install(t *testing.T, l *Library, name string, data []byte) error {
	t.Helper()
	u, err := l.Begin(name, int64(len(data)), sum(data))
	if err != nil {
		return err
	}
	if _, err := u.Add(0, data); err != nil {
		t.Fatal(err)
	}
	_, err = u.Finish()
	return err
}

func TestLibrary_InstallsListsAndRemoves(t *testing.T) {
	folder := t.TempDir()
	l, err := Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := install(t, l, "rain", picture(t)); err != nil {
		t.Fatal(err)
	}
	if err := install(t, l, "rain", picture(t)); !errors.Is(err, ErrExists) {
		t.Errorf("second install = %v", err)
	}
	if err := os.WriteFile(filepath.Join(folder, "junk.gif"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	if list := again.List(); len(list) != 1 || list[0].Name != "rain" || list[0].Frames != 1 {
		t.Fatalf("after restart: %+v", list)
	}
	if _, err := again.Load("rain"); err != nil {
		t.Error(err)
	}
	if err := again.Remove("rain"); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Load("rain"); !errors.Is(err, ErrNotFound) || len(again.List()) != 0 {
		t.Errorf("after remove: %v", err)
	}
}

func TestLibrary_RefusesBadUploads(t *testing.T) {
	folder := t.TempDir()
	l, err := Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	data := picture(t)
	for _, name := range []string{"", "..", "../x", "a/b", `a\b`, "A", "-a", "a.gif"} {
		if _, err := l.Begin(name, 10, sum(data)); !errors.Is(err, ErrUpload) {
			t.Errorf("Begin(%q) = %v", name, err)
		}
	}
	if _, err := l.Begin("big", animation.MaxBytes+1, sum(data)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big upload = %v", err)
	}
	u, err := l.Begin("one", int64(len(data)), sum(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Begin("two", 1, sum(data)); !errors.Is(err, ErrBusy) {
		t.Errorf("second upload = %v", err)
	}
	if _, err := u.Add(5, data); !errors.Is(err, ErrUpload) {
		t.Errorf("wrong offset = %v", err)
	}
	if _, err := u.Add(0, append(data, 0)); !errors.Is(err, ErrUpload) {
		t.Errorf("too many bytes = %v", err)
	}
	if _, err := u.Finish(); !errors.Is(err, ErrUpload) {
		t.Errorf("incomplete finish = %v", err)
	}
	if err := install(t, l, "text", []byte("not a gif")); !errors.Is(err, animation.ErrInvalid) {
		t.Errorf("text file = %v", err)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
		t.Errorf("folder has %d files, %v", len(entries), err)
	}
}
