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
	"sync"
	"syscall"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/adjust"
	"github.com/atamanahmet/lumadeck-screen/internal/app"
	"github.com/atamanahmet/lumadeck-screen/internal/config"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/gpio"
	"github.com/atamanahmet/lumadeck-screen/internal/library"
	"github.com/atamanahmet/lumadeck-screen/internal/music"
	"github.com/atamanahmet/lumadeck-screen/internal/render"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
	"github.com/atamanahmet/lumadeck-screen/internal/server"
	"github.com/atamanahmet/lumadeck-screen/internal/spidev"
	"github.com/atamanahmet/lumadeck-screen/internal/st7789"
	"github.com/atamanahmet/lumadeck-screen/internal/statefile"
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
	settings, err := config.Parse(text, os.Getenv("XDG_RUNTIME_DIR"), home)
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
	selection, err := statefile.Load(settings.StatePath)
	if err != nil {
		log.Print(err)
	}
	store, err := library.Open(settings.AnimationDir)
	if err != nil {
		return err
	}
	listener, err := server.Listen(settings.ControlPath)
	if err != nil {
		return err
	}
	defer listener.Close()
	panel := st7789.New(spi, data, reset, time.Sleep, settings.Rotation)
	if err := panel.Start(); err != nil {
		return err
	}
	options := screen.Options{
		Display:   adjust.New(panel),
		Renderer:  renderer,
		Player:    settings.Player,
		Selection: selection,
		Load:      func(name string) (screen.Frames, error) { return store.Load(name) },
		Save:      func(s domain.Selection) error { return statefile.Save(settings.StatePath, s) },
	}
	if backlight != nil {
		options.Backlight = backlight
	}
	return serve(ctx, settings, listener, screen.New(options), store, renderer)
}

// serve runs the control socket and the player follower until a signal or a failure.
func serve(ctx context.Context, settings config.Config, listener net.Listener, target *screen.Screen, store *library.Library, covers *render.Renderer) error {
	if err := target.Start(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := make(chan error, 3)
	var tasks sync.WaitGroup
	tasks.Go(func() {
		if err := server.Serve(ctx, listener, target, store); err != nil {
			failures <- err
		}
	})
	tasks.Go(func() {
		if err := target.Animate(ctx); err != nil {
			failures <- err
		}
	})
	if settings.Player {
		runner := app.Runner{
			Dial: func(ctx context.Context) (io.ReadWriteCloser, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", settings.SocketPath)
			},
			Sink:    target,
			Covers:  covers,
			Folders: music.Covers{Root: settings.Music, Decode: covers.Scale},
			After:   time.After,
			Report:  func(err error) { log.Print(err) },
		}
		tasks.Go(func() {
			if err := runner.Run(ctx); err != nil {
				failures <- err
			}
		})
	}
	var err error
	select {
	case <-ctx.Done():
	case err = <-target.Failed():
	case err = <-failures:
	}
	cancel()
	tasks.Wait()
	return errors.Join(err, target.Off())
}
