// Package music reads the cover pictures of the music folder.
package music

import (
	"image"
	"io"
	"os"
	"path"
)

// Covers finds the cover of an album folder.
type Covers struct {
	// Root is the music folder.
	Root string
	// Decode turns a picture file into a cover, nil when it cannot be used.
	Decode func(io.ReadSeeker) image.Image
}

// Folder returns the cover of a folder given relative to the music folder, nil when there is none.
// Nothing outside the music folder can be read.
func (c Covers) Folder(dir string) image.Image {
	root, err := os.OpenRoot(c.Root)
	if err != nil {
		return nil
	}
	defer root.Close()
	for _, name := range []string{"cover.jpg", "cover.png"} {
		if cover := c.read(root, path.Join(dir, name)); cover != nil {
			return cover
		}
	}
	return nil
}

// read skips anything but a regular file, opening a named pipe would block.
func (c Covers) read(root *os.Root, name string) image.Image {
	if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	file, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer file.Close()
	return c.Decode(file)
}
