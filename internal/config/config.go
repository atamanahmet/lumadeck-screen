// Package config reads the settings from a JSON file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	defaultFont = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	lastPin     = 27
	// maxSpeedHz is the 16 ns write cycle of the ST7789.
	maxSpeedHz = 62_500_000
)

// Config is the checked settings. A nil BacklightPin means no backlight control.
type Config struct {
	DCPin        *int `json:"dc_pin"`
	ResetPin     *int `json:"reset_pin"`
	BacklightPin *int `json:"backlight_pin"`
	SPIPort      int  `json:"spi_port"`
	SPIDevice    int  `json:"spi_device"`
	SPIMode      int  `json:"spi_mode"`
	SPISpeedHz   int  `json:"spi_speed_hz"`
	Rotation     int  `json:"rotation"`
	// Player turns following the player on. It is on unless set to false.
	Player       bool   `json:"player"`
	SocketPath   string `json:"socket_path"`
	ControlPath  string `json:"control_socket_path"`
	StatePath    string `json:"state_path"`
	AnimationDir string `json:"animation_dir"`
	FontPath     string `json:"font_path"`
	// Music is the music folder of the player, read for cover pictures.
	Music string `json:"music"`
}

// Parse checks the config text. Unknown keys are an error.
func Parse(text []byte, runtimeDir, home string) (Config, error) {
	c := Config{SPISpeedHz: 40_000_000, FontPath: defaultFont, Player: true}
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
	case c.SPIPort != 0:
		return Config{}, errors.New("spi_port must be 0, the other port uses the DAC pins")
	case c.SPIDevice != 0 && c.SPIDevice != 1:
		return Config{}, errors.New("spi_device must be 0 or 1")
	case c.SPIMode < 0 || c.SPIMode > 3:
		return Config{}, errors.New("spi_mode must be 0 to 3")
	case c.SPISpeedHz <= 0 || c.SPISpeedHz > maxSpeedHz:
		return Config{}, fmt.Errorf("spi_speed_hz must be 1 to %d", maxSpeedHz)
	case c.Rotation != 0 && c.Rotation != 90 && c.Rotation != 180 && c.Rotation != 270:
		return Config{}, errors.New("rotation must be 0, 90, 180 or 270")
	}
	if err := c.checkPins(); err != nil {
		return Config{}, err
	}
	if c.StatePath == "" {
		c.StatePath = home + "/.local/share/lumadeck/screen-state.json"
	}
	if c.AnimationDir == "" {
		c.AnimationDir = home + "/.local/share/lumadeck/animations"
	}
	if c.Music == "" {
		c.Music = home + "/Music"
	}
	if runtimeDir == "" && (c.ControlPath == "" || (c.Player && c.SocketPath == "")) {
		return Config{}, errors.New("XDG_RUNTIME_DIR is not set, set socket_path and control_socket_path")
	}
	if c.SocketPath == "" {
		c.SocketPath = runtimeDir + "/lumadeck/player.sock"
	}
	if c.ControlPath == "" {
		c.ControlPath = runtimeDir + "/lumadeck/screen.sock"
	}
	return c, nil
}

// checkPins refuses pins that are off the header, taken by other hardware or used twice.
func (c Config) checkPins() error {
	taken := map[int]string{
		0: "the ID EEPROM", 1: "the ID EEPROM",
		7: "SPI", 8: "SPI", 9: "SPI", 10: "SPI", 11: "SPI",
		14: "the serial port", 15: "the serial port",
		18: "the DAC", 19: "the DAC", 20: "the DAC", 21: "the DAC",
	}
	pins := []int{*c.DCPin, *c.ResetPin}
	if c.BacklightPin != nil {
		pins = append(pins, *c.BacklightPin)
	}
	for _, pin := range pins {
		if pin < 0 || pin > lastPin {
			return fmt.Errorf("pin %d is not between 0 and %d", pin, lastPin)
		}
		if owner, ok := taken[pin]; ok {
			return fmt.Errorf("pin %d is used by %s", pin, owner)
		}
		taken[pin] = "another setting"
	}
	return nil
}
