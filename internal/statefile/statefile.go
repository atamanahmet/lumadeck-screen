// Package statefile keeps the selection over a restart.
package statefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/atamanahmet/lumadeck-screen/internal/atomicfile"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type state struct {
	Mode      domain.Mode `json:"mode"`
	Animation string      `json:"animation,omitempty"`
	Picture   picture     `json:"picture"`
}

type picture struct {
	Brightness int        `json:"brightness"`
	Contrast   int        `json:"contrast"`
	Gamma      int        `json:"gamma"`
	Saturation int        `json:"saturation"`
	Fit        domain.Fit `json:"fit"`
}

// Load returns the saved selection, an empty one with the default picture when nothing was saved.
func Load(path string) (domain.Selection, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Selection{Picture: domain.DefaultPicture()}, nil
	}
	if err != nil {
		return domain.Selection{}, fmt.Errorf("read state: %w", err)
	}
	saved := state{Picture: picture(domain.DefaultPicture())}
	if err := json.Unmarshal(data, &saved); err != nil {
		return domain.Selection{}, fmt.Errorf("state file %s is not valid: %w", path, err)
	}
	return domain.Selection{Mode: saved.Mode, Animation: saved.Animation, Picture: domain.Picture(saved.Picture).Repaired()}, nil
}

// Save replaces the file in one step.
func Save(path string, selection domain.Selection) error {
	data, err := json.Marshal(state{Mode: selection.Mode, Animation: selection.Animation, Picture: picture(selection.Picture)})
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("make state folder: %w", err)
	}
	return atomicfile.Write(path+".tmp", path, data)
}
