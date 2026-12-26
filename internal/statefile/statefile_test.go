package statefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "state.json")
	if mode, err := Load(path); mode != "" || err != nil {
		t.Fatalf("Load(missing) = %q, %v", mode, err)
	}
	for _, want := range []domain.Mode{domain.ModeOff, domain.ModeAnimation} {
		if err := Save(path, want); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(path); got != want || err != nil {
			t.Errorf("Load() = %q, %v, want %q", got, err, want)
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("Load(broken) = nil error")
	}
}
