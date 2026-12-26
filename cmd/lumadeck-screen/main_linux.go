// Command lumadeck-screen shows the player on an ST7789 panel.
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/app"
	"github.com/atamanahmet/lumadeck-screen/internal/config"
	"github.com/atamanahmet/lumadeck-screen/internal/gpio"
	"github.com/atamanahmet/lumadeck-screen/internal/render"
	"github.com/atamanahmet/lumadeck-screen/internal/spidev"
	"github.com/atamanahmet/lumadeck-screen/internal/st7789"
)

// main exits with an error when the panel cannot be used. The service manager starts it again.
func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
	renderer, err := render.New(settings.FontPath)
	if err != nil {
		return err
	}
	var backlight *gpio.Pin
	if settings.BacklightPin != nil {
		if backlight, err = gpio.Open(*settings.BacklightPin); err != nil {
			return err
		}
		defer backlight.Close()
	}
	panel := st7789.New(spi, data, reset, time.Sleep, settings.Rotation)
	if err := panel.Start(); err != nil {
		return err
	}
	if err := panel.Show(renderer.Message("Connecting")); err != nil {
		return err
	}
	if backlight != nil {
		if err := backlight.Set(true); err != nil {
			return err
		}
	}

	runner := app.Runner{
		Dial: func(ctx context.Context) (io.ReadWriteCloser, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", settings.SocketPath)
		},
		Display:  panel,
		Renderer: renderer,
		After:    time.After,
		Report:   func(err error) { log.Print(err) },
	}
	if err := runner.Run(ctx); err != nil {
		return err
	}
	return turnOff(panel, renderer, backlight)
}

// turnOff blanks the panel and switches the backlight off. The backlight may be nil.
func turnOff(panel *st7789.Panel, renderer *render.Renderer, backlight *gpio.Pin) error {
	err := panel.Show(renderer.Message(""))
	if backlight != nil {
		err = errors.Join(err, backlight.Set(false))
	}
	return err
}
