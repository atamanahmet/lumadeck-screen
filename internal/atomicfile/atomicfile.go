// Package atomicfile replaces a file so that a power cut leaves the old or the new content.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
)

// Write stores data in temporary, flushes it, then renames it to path.
// Both must be in the same folder.
func Write(temporary, path string, data []byte) error {
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("replace file: %w", err)
	}
	return nil
}
