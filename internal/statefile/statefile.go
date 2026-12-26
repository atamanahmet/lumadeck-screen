// Package statefile keeps the selected mode over a restart.
package statefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

type state struct {
	Mode domain.Mode `json:"mode"`
}

// Load returns the saved mode, the empty mode when nothing was saved.
func Load(path string) (domain.Mode, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read state: %w", err)
	}
	var saved state
	if err := json.Unmarshal(data, &saved); err != nil {
		return "", fmt.Errorf("state file %s is not valid: %w", path, err)
	}
	return saved.Mode, nil
}

// Save replaces the file in one step.
func Save(path string, mode domain.Mode) error {
	data, err := json.Marshal(state{Mode: mode})
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("make state folder: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}
