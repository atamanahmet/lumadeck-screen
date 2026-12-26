// Package spidev writes to a Linux SPI device.
package spidev

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	writeMode     = 0x40016B01
	writeMaxSpeed = 0x40046B04
	// chunk is the default largest write of the spidev driver.
	chunk = 4096
)

// Device is an open SPI device.
type Device struct {
	file *os.File
}

// Open opens /dev/spidev<port>.<device> and sets mode and speed.
func Open(port, device int, mode uint8, speedHz uint32) (*Device, error) {
	file, err := os.OpenFile(fmt.Sprintf("/dev/spidev%d.%d", port, device), os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open spi: %w", err)
	}
	for _, setting := range []struct {
		request uintptr
		value   unsafe.Pointer
	}{
		{writeMode, unsafe.Pointer(&mode)},
		{writeMaxSpeed, unsafe.Pointer(&speedHz)},
	} {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), setting.request, uintptr(setting.value))
		if errno != 0 {
			return nil, fmt.Errorf("set up spi: %w", errno)
		}
	}
	return &Device{file: file}, nil
}

// Write sends b in pieces the driver accepts.
func (d *Device) Write(b []byte) (int, error) {
	sent := 0
	for sent < len(b) {
		n, err := d.file.Write(b[sent:min(sent+chunk, len(b))])
		sent += n
		if err != nil {
			return sent, fmt.Errorf("write spi: %w", err)
		}
	}
	return sent, nil
}

// Close closes the device.
func (d *Device) Close() error {
	return d.file.Close()
}
