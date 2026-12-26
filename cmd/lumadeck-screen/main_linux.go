// Command lumadeck-screen shows the player on an ST7789 panel.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/app"
	"github.com/atamanahmet/lumadeck-screen/internal/config"
	"github.com/atamanahmet/lumadeck-screen/internal/gpio"
	"github.com/atamanahmet/lumadeck-screen/internal/render"
	"github.com/atamanahmet/lumadeck-screen/internal/spidev"
	"github.com/atamanahmet/lumadeck-screen/internal/st7789"
)

// main exits with an error when the player goes away. The service manager starts it again.
func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := flag.String("config", filepath.Join(home, ".config/lumadeck/screen.json"), "config file")
	flag.Parse()
	text, err := os.ReadFile(*path)
	if err != nil {
		return err
	}
	settings, err := config.Parse(text, os.Getenv("XDG_RUNTIME_DIR"))
	if err != nil {
		return err
	}

	spi, err := spidev.Open(settings.SPIPort, settings.SPIDevice, uint8(settings.SPIMode), uint32(settings.SPISpeedHz))
	if err != nil {
		return err
	}
	defer spi.Close()
	data, err := gpio.Open(*settings.DCPin)
	if err != nil {
		return err
	}
	defer data.Close()
	reset, err := gpio.Open(*settings.ResetPin)
	if err != nil {
		return err
	}
	defer reset.Close()
	panel := st7789.New(spi, data, reset, time.Sleep, settings.Rotation)
	if err := panel.Start(); err != nil {
		return err
	}
	if settings.BacklightPin != nil {
		backlight, err := gpio.Open(*settings.BacklightPin)
		if err != nil {
			return err
		}
		defer backlight.Close()
		if err := backlight.Set(true); err != nil {
			return err
		}
	}
	renderer, err := render.New(settings.FontPath)
	if err != nil {
		return err
	}

	err = follow(settings.SocketPath, panel, renderer)
	if err == nil {
		err = errors.New("player closed the connection")
	}
	if showErr := panel.Show(renderer.Message("Player offline")); showErr != nil {
		return errors.Join(err, showErr)
	}
	return err
}

func follow(socket string, display app.Display, renderer app.Renderer) error {
	connection, err := net.Dial("unix", socket)
	if err != nil {
		return fmt.Errorf("connect to player: %w", err)
	}
	defer connection.Close()
	return app.Follow(connection, connection, display, renderer)
}
