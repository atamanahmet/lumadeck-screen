// Package cli runs the commands of lumadeck-screenctl.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/atamanahmet/lumadeck-screen/internal/animation"
	"github.com/atamanahmet/lumadeck-screen/internal/client"
	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const usage = `usage: lumadeck-screenctl [-socket path] <command>

  status
  mode auto|now_playing|animation|off
  picture [brightness=N] [contrast=N] [gamma=N] [saturation=N] [fit=fit|fill|stretch]
  picture reset
  anim list
  anim add <file.gif> [name]
  anim use <name>
  anim rm <name>
`

var errUsage = errors.New("wrong usage")

// Run runs one command and returns the exit code.
func Run(ctx context.Context, args []string, runtimeDir string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("lumadeck-screenctl", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	socket := flags.String("socket", "", "control socket of the screen service")
	if err := flags.Parse(args); err != nil {
		fmt.Fprint(errOut, usage)
		return 2
	}
	command, err := parse(flags.Args())
	if err != nil {
		fmt.Fprint(errOut, usage)
		return 2
	}
	path := *socket
	if path == "" {
		if runtimeDir == "" {
			fmt.Fprintln(errOut, "XDG_RUNTIME_DIR is not set, use -socket")
			return 1
		}
		path = runtimeDir + "/lumadeck/screen.sock"
	}
	c, err := client.Dial(ctx, path)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer c.Close()
	if err := command(c, out); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

type command func(c *client.Client, out io.Writer) error

// parse picks the command before anything connects.
func parse(args []string) (command, error) {
	switch {
	case len(args) == 1 && args[0] == "status":
		return status, nil
	case len(args) == 2 && args[0] == "mode":
		return func(c *client.Client, _ io.Writer) error { return c.SetMode(args[1]) }, nil
	case len(args) == 2 && args[0] == "picture" && args[1] == "reset":
		return func(c *client.Client, _ io.Writer) error {
			return c.SetPicture(control.Picture(domain.DefaultPicture()))
		}, nil
	case len(args) >= 2 && args[0] == "picture":
		return picture(args[1:])
	case len(args) == 2 && args[0] == "anim" && args[1] == "list":
		return list, nil
	case (len(args) == 3 || len(args) == 4) && args[0] == "anim" && args[1] == "add":
		file := args[2]
		name := defaultName(file)
		if len(args) == 4 {
			name = args[3]
		}
		return func(c *client.Client, out io.Writer) error { return add(c, out, file, name) }, nil
	case len(args) == 3 && args[0] == "anim" && args[1] == "use":
		return func(c *client.Client, _ io.Writer) error { return c.Select(args[2]) }, nil
	case len(args) == 3 && args[0] == "anim" && args[1] == "rm":
		return func(c *client.Client, _ io.Writer) error { return c.Remove(args[2]) }, nil
	}
	return nil, errUsage
}

func status(c *client.Client, out io.Writer) error {
	state, err := c.State()
	if err != nil {
		return err
	}
	selected := "none"
	if state.Animation != nil {
		selected = *state.Animation
	}
	fmt.Fprintf(out, "mode:      %s\nshowing:   %s\nanimation: %s\nplayer:    %s\n", state.Mode, state.Showing, selected, state.Player)
	p := state.Picture
	fmt.Fprintf(out, "picture:   brightness=%d contrast=%d gamma=%d saturation=%d fit=%s\n", p.Brightness, p.Contrast, p.Gamma, p.Saturation, p.Fit)
	if state.Error != nil {
		fmt.Fprintf(out, "error:     %s\n", state.Error.Message)
	}
	return nil
}

// picture reads name=value pairs. Values not named stay as the screen has them.
func picture(pairs []string) (command, error) {
	changes := map[string]int{}
	var fit domain.Fit
	for _, pair := range pairs {
		name, text, _ := strings.Cut(pair, "=")
		if name == "fit" {
			if text == "" || fit != "" {
				return nil, errUsage
			}
			fit = domain.Fit(text)
			continue
		}
		value, err := strconv.Atoi(text)
		_, repeated := changes[name]
		known := slices.Contains([]string{"brightness", "contrast", "gamma", "saturation"}, name)
		if err != nil || repeated || !known {
			return nil, errUsage
		}
		changes[name] = value
	}
	return func(c *client.Client, _ io.Writer) error {
		state, err := c.State()
		if err != nil {
			return err
		}
		settings := state.Picture
		for name, field := range map[string]*int{
			"brightness": &settings.Brightness,
			"contrast":   &settings.Contrast,
			"gamma":      &settings.Gamma,
			"saturation": &settings.Saturation,
		} {
			if value, ok := changes[name]; ok {
				*field = value
			}
		}
		if fit != "" {
			settings.Fit = fit
		}
		return c.SetPicture(settings)
	}, nil
}

func list(c *client.Client, out io.Writer) error {
	animations, err := c.Animations()
	if err != nil {
		return err
	}
	for _, a := range animations {
		fmt.Fprintf(out, "%s  %d frames  %.1f s  %d KiB\n", a.Name, a.Frames, float64(a.DurationMS)/1000, (a.Size+1023)/1024)
	}
	return nil
}

func defaultName(file string) string {
	base := filepath.Base(file)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	return strings.ReplaceAll(strings.ToLower(base), " ", "-")
}

func add(c *client.Client, out io.Writer, file, name string) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > animation.MaxBytes {
		return fmt.Errorf("%s must be a file of at most %d MiB", file, animation.MaxBytes>>20)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	err = c.Install(name, data)
	var refused *control.Error
	if errors.As(err, &refused) && refused.Code == control.CodeInvalidArgs {
		return fmt.Errorf("%w (a name takes a-z, 0-9, - and _, at most 64, got %q)", err, name)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "added %s\n", name)
	return nil
}
