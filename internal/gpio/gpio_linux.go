// Package gpio drives output pins through the Linux GPIO character device, version 2.
package gpio

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	getLine    = 0xC250B407
	setValues  = 0xC010B40F
	flagOutput = 1 << 3
)

type attribute struct {
	id, padding uint32
	value, mask uint64
}

type lineConfig struct {
	flags      uint64
	attributes uint32
	padding    [5]uint32
	attribute  [10]attribute
}

type lineRequest struct {
	offsets    [64]uint32
	consumer   [32]byte
	config     lineConfig
	lines      uint32
	bufferSize uint32
	padding    [5]uint32
	fd         int32
}

type lineValues struct {
	bits, mask uint64
}

// The ioctl numbers carry these sizes, so a wrong layout must not compile.
var (
	_ [592]byte = [unsafe.Sizeof(lineRequest{})]byte{}
	_ [16]byte  = [unsafe.Sizeof(lineValues{})]byte{}
)

// Pin is an output pin. It starts low.
type Pin struct {
	file *os.File
}

// Open takes a pin of /dev/gpiochip0. The offset is the BCM number on a Pi Zero.
func Open(offset int) (*Pin, error) {
	chip, err := os.Open("/dev/gpiochip0")
	if err != nil {
		return nil, fmt.Errorf("open gpio: %w", err)
	}
	defer chip.Close()
	request := lineRequest{lines: 1, config: lineConfig{flags: flagOutput}}
	request.offsets[0] = uint32(offset)
	copy(request.consumer[:], "lumadeck-screen")
	if err := ioctl(chip.Fd(), getLine, unsafe.Pointer(&request)); err != nil {
		return nil, fmt.Errorf("take gpio %d: %w", offset, err)
	}
	return &Pin{file: os.NewFile(uintptr(request.fd), "gpio line")}, nil
}

// Set drives the pin high or low.
func (p *Pin) Set(high bool) error {
	values := lineValues{mask: 1}
	if high {
		values.bits = 1
	}
	if err := ioctl(p.file.Fd(), setValues, unsafe.Pointer(&values)); err != nil {
		return fmt.Errorf("set gpio: %w", err)
	}
	return nil
}

// Close frees the pin.
func (p *Pin) Close() error {
	return p.file.Close()
}

func ioctl(fd, request uintptr, argument unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(argument))
	if errno != 0 {
		return errno
	}
	return nil
}
