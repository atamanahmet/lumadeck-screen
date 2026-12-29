package music

import (
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestFolder_ReadsOnlyInsideTheMusicFolder(t *testing.T) {
	outside := t.TempDir()
	root := filepath.Join(outside, "music")
	for name, text := range map[string]string{
		"cover.jpg":                         "outside",
		"music/Album/cover.jpg":             "jpg",
		"music/Album/cover.png":             "png",
		"music/Artist - Album/cover.png":    "png",
		"music/Broken/cover.jpg":            "bad",
		"music/Broken/cover.png":            "png",
		"music/Empty/01 - Song.flac":        "song",
		"music/Folder/cover.jpg/inside.txt": "folder",
	} {
		file := filepath.Join(outside, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var read string
	covers := Covers{Root: root, Decode: func(r io.ReadSeeker) image.Image {
		data, err := io.ReadAll(r)
		if err != nil || string(data) == "bad" {
			return nil
		}
		read = string(data)
		return image.NewUniform(nil)
	}}
	for dir, want := range map[string]string{
		"Album":          "jpg",
		"Artist - Album": "png",
		"Broken":         "png",
		"Empty":          "",
		"Folder":         "",
		"Missing":        "",
		"..":             "",
		"Album/../..":    "",
		outside:          "",
	} {
		read = ""
		if cover := covers.Folder(dir); read != want || (cover != nil) != (want != "") {
			t.Errorf("Folder(%q) read %q, want %q", dir, read, want)
		}
	}
}
