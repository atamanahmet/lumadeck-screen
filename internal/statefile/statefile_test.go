package statefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "state.json")
	if got, err := Load(path); got != (domain.Selection{}) || err != nil {
		t.Fatalf("Load(missing) = %+v, %v", got, err)
	}
	for _, want := range []domain.Selection{{Mode: domain.ModeOff}, {Mode: domain.ModeAnimation, Animation: "rain"}} {
		if err := Save(path, want); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(path); got != want || err != nil {
			t.Errorf("Load() = %+v, %v, want %+v", got, err, want)
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("Load(broken) = nil error")
	}
}
