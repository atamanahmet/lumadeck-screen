// Package st7789 drives a 240x240 ST7789 panel on SPI, in 18 bit colour.
package st7789

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"time"
)

const (
	size         = 240
	stride       = size * 3
	softReset    = 0x01
	sleepOut     = 0x11
	invertOn     = 0x21
	displayOn    = 0x29
	columns      = 0x2A
	rows         = 0x2B
	memoryWrite  = 0x2C
	addressMode  = 0x36
	pixelFormat  = 0x3A
	eighteenBits = 0x66
)

// Pin is an output pin.
type Pin interface {
	Set(high bool) error
}

// Panel sends only the part of the picture that changed.
type Panel struct {
	spi         io.Writer
	data, reset Pin
	sleep       func(time.Duration)
	rotation    int
	shown       []byte
}

// New returns a panel. The rotation is 0, 90, 180 or 270, clockwise.
func New(spi io.Writer, data, reset Pin, sleep func(time.Duration), rotation int) *Panel {
	return &Panel{spi: spi, data: data, reset: reset, sleep: sleep, rotation: rotation}
}

// Start resets the panel and turns it on.
func (p *Panel) Start() error {
	if err := p.reset.Set(false); err != nil {
		return fmt.Errorf("reset panel: %w", err)
	}
	p.sleep(10 * time.Millisecond)
	if err := p.reset.Set(true); err != nil {
		return fmt.Errorf("reset panel: %w", err)
	}
	p.sleep(120 * time.Millisecond)
	for _, step := range []struct {
		code byte
		data []byte
		wait time.Duration
	}{
		{code: softReset, wait: 150 * time.Millisecond},
		{code: sleepOut, wait: 120 * time.Millisecond},
		{code: pixelFormat, data: []byte{eighteenBits}},
		{code: addressMode, data: []byte{0}},
		{code: invertOn},
		{code: displayOn},
	} {
		if err := p.command(step.code, step.data); err != nil {
			return err
		}
		if step.wait > 0 {
			p.sleep(step.wait)
		}
	}
	return nil
}

// Show sends a 240x240 picture. After a failed send the next picture is sent whole.
func (p *Panel) Show(picture *image.RGBA) error {
	if picture.Bounds() != image.Rect(0, 0, size, size) {
		return fmt.Errorf("picture is %v, want 240x240", picture.Bounds())
	}
	frame := p.pack(picture)
	box := changed(p.shown, frame)
	if box.Empty() {
		return nil
	}
	p.shown = nil
	data := make([]byte, 0, box.Dx()*box.Dy()*3)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		data = append(data, frame[y*stride+box.Min.X*3:y*stride+box.Max.X*3]...)
	}
	if err := p.command(columns, span(box.Min.X, box.Max.X-1)); err != nil {
		return err
	}
	if err := p.command(rows, span(box.Min.Y, box.Max.Y-1)); err != nil {
		return err
	}
	if err := p.command(memoryWrite, data); err != nil {
		return err
	}
	p.shown = frame
	return nil
}

func (p *Panel) pack(picture *image.RGBA) []byte {
	frame := make([]byte, size*stride)
	for y := range size {
		for x := range size {
			sx, sy := x, y
			switch p.rotation {
			case 90:
				sx, sy = y, size-1-x
			case 180:
				sx, sy = size-1-x, size-1-y
			case 270:
				sx, sy = size-1-y, x
			}
			from := picture.PixOffset(sx, sy)
			copy(frame[y*stride+x*3:], picture.Pix[from:from+3])
		}
	}
	return frame
}

func changed(before, after []byte) image.Rectangle {
	if before == nil {
		return image.Rect(0, 0, size, size)
	}
	var box image.Rectangle
	for y := range size {
		start := y * stride
		if bytes.Equal(before[start:start+stride], after[start:start+stride]) {
			continue
		}
		for x := range size {
			at := start + x*3
			if !bytes.Equal(before[at:at+3], after[at:at+3]) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func (p *Panel) command(code byte, data []byte) error {
	if err := p.send(false, []byte{code}); err != nil {
		return fmt.Errorf("command %#x: %w", code, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := p.send(true, data); err != nil {
		return fmt.Errorf("data of command %#x: %w", code, err)
	}
	return nil
}

func (p *Panel) send(isData bool, b []byte) error {
	if err := p.data.Set(isData); err != nil {
		return err
	}
	_, err := p.spi.Write(b)
	return err
}

func span(first, last int) []byte {
	out := binary.BigEndian.AppendUint16(nil, uint16(first))
	return binary.BigEndian.AppendUint16(out, uint16(last))
}
