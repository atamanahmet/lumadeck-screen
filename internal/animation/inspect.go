// Package animation reads GIF animations and plays them frame by frame.
package animation

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/gif"
	"time"
)

const (
	// MaxBytes is the largest accepted file.
	MaxBytes  = 4 << 20
	panelSide = 240
	maxSide   = 480
	minDelay  = 66 * time.Millisecond
	// maxDecoded bounds the memory of the decoded frames.
	maxDecoded = 32 << 20
	// frameCost is counted for each frame on top of its pixels, for its palette and headers.
	frameCost = 8 << 10

	extension   = 0x21
	imageBlock  = 0x2C
	trailer     = 0x3B
	control     = 0xF9
	comment     = 0xFE
	application = 0xFF
)

// ErrInvalid means the file is not an animation within the limits.
var ErrInvalid = errors.New("not a usable animation")

// Info describes an animation without decoding its pixels.
type Info struct {
	Frames   int
	Duration time.Duration
}

type blocks struct {
	data []byte
	at   int
}

// Inspect checks the limits by walking the blocks, so no frame is decoded.
func Inspect(data []byte) (Info, error) {
	if len(data) > MaxBytes {
		return Info{}, fmt.Errorf("%w: file is too large", ErrInvalid)
	}
	config, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Info{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxSide || config.Height > maxSide {
		return Info{}, fmt.Errorf("%w: size must be 1x1 to 480x480", ErrInvalid)
	}
	b := &blocks{data: data}
	header, ok := b.next(13)
	if !ok || !b.skipColours(header[10]) {
		return Info{}, fmt.Errorf("%w: cut off", ErrInvalid)
	}
	var info Info
	delay := time.Duration(0)
	decoded := 0
	for {
		kind, ok := b.next(1)
		if !ok {
			return Info{}, fmt.Errorf("%w: cut off", ErrInvalid)
		}
		switch kind[0] {
		case trailer:
			if info.Frames == 0 {
				return Info{}, fmt.Errorf("%w: no frames", ErrInvalid)
			}
			return info, nil
		case extension:
			value, ok := b.extension()
			if !ok {
				return Info{}, fmt.Errorf("%w: extension is not supported", ErrInvalid)
			}
			if value >= 0 {
				delay = time.Duration(value) * 10 * time.Millisecond
			}
		case imageBlock:
			descriptor, ok := b.next(9)
			if !ok || !b.skipColours(descriptor[8]) {
				return Info{}, fmt.Errorf("%w: cut off", ErrInvalid)
			}
			if _, ok := b.next(1); !ok || !b.skipData() {
				return Info{}, fmt.Errorf("%w: cut off", ErrInvalid)
			}
			width, height := int(binary.LittleEndian.Uint16(descriptor[4:6])), int(binary.LittleEndian.Uint16(descriptor[6:8]))
			if width > maxSide || height > maxSide {
				return Info{}, fmt.Errorf("%w: frame is larger than 480x480", ErrInvalid)
			}
			decoded += width*height + frameCost
			if decoded > maxDecoded {
				return Info{}, fmt.Errorf("%w: frames take more than %d MiB", ErrInvalid, maxDecoded>>20)
			}
			info.Frames++
			info.Duration += max(delay, minDelay)
			delay = 0
		default:
			return Info{}, fmt.Errorf("%w: unknown block", ErrInvalid)
		}
	}
}

func (b *blocks) next(n int) ([]byte, bool) {
	if n > len(b.data)-b.at {
		return nil, false
	}
	out := b.data[b.at : b.at+n]
	b.at += n
	return out, true
}

func (b *blocks) skipColours(flags byte) bool {
	if flags&0x80 == 0 {
		return true
	}
	_, ok := b.next(3 << (flags&7 + 1))
	return ok
}

func (b *blocks) skipData() bool {
	for {
		size, ok := b.next(1)
		if !ok {
			return false
		}
		if size[0] == 0 {
			return true
		}
		if _, ok := b.next(int(size[0])); !ok {
			return false
		}
	}
}

// extension skips one extension and returns its frame delay, or -1 when it has none.
// Only forms that the decoder reads the same way are accepted.
func (b *blocks) extension() (int, bool) {
	label, ok := b.next(1)
	if !ok {
		return 0, false
	}
	switch label[0] {
	case control:
		body, ok := b.next(6)
		if !ok || body[0] != 4 || body[5] != 0 {
			return 0, false
		}
		return int(binary.LittleEndian.Uint16(body[2:4])), true
	case application:
		if b.at >= len(b.data) || b.data[b.at] == 0 {
			return 0, false
		}
		return -1, b.skipData()
	case comment:
		return -1, b.skipData()
	}
	return 0, false
}
