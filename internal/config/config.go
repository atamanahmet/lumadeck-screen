// Package config reads the settings from a JSON file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const defaultFont = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"

// Config is the checked settings. A nil BacklightPin means no backlight control.
type Config struct {
	DCPin        *int   `json:"dc_pin"`
	ResetPin     *int   `json:"reset_pin"`
	BacklightPin *int   `json:"backlight_pin"`
	SPIPort      int    `json:"spi_port"`
	SPIDevice    int    `json:"spi_device"`
	SPIMode      int    `json:"spi_mode"`
	SPISpeedHz   int    `json:"spi_speed_hz"`
	Rotation     int    `json:"rotation"`
	SocketPath   string `json:"socket_path"`
	FontPath     string `json:"font_path"`
}

// Parse checks the config text. Unknown keys are an error.
func Parse(text []byte, runtimeDir string) (Config, error) {
	c := Config{SPISpeedHz: 40_000_000, FontPath: defaultFont}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("config is not valid: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("config is not valid: text after the object")
	}
	switch {
	case c.DCPin == nil || c.ResetPin == nil:
		return Config{}, errors.New("dc_pin and reset_pin are required")
	case *c.DCPin < 0 || *c.ResetPin < 0 || (c.BacklightPin != nil && *c.BacklightPin < 0):
		return Config{}, errors.New("a pin must not be negative")
	case c.SPIPort < 0 || c.SPIDevice < 0:
		return Config{}, errors.New("spi_port and spi_device must not be negative")
	case c.SPIMode < 0 || c.SPIMode > 3:
		return Config{}, errors.New("spi_mode must be 0 to 3")
	case c.SPISpeedHz <= 0:
		return Config{}, errors.New("spi_speed_hz must be positive")
	case c.Rotation != 0 && c.Rotation != 90 && c.Rotation != 180 && c.Rotation != 270:
		return Config{}, errors.New("rotation must be 0, 90, 180 or 270")
	}
	if c.SocketPath != "" {
		return c, nil
	}
	if runtimeDir == "" {
		return Config{}, errors.New("XDG_RUNTIME_DIR is not set, set socket_path")
	}
	c.SocketPath = runtimeDir + "/lumadeck/player.sock"
	return c, nil
}
