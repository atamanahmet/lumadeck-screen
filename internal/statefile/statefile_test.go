package statefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "state.json")
	if got, err := Load(path); got != (domain.Selection{Picture: domain.DefaultPicture()}) || err != nil {
		t.Fatalf("Load(missing) = %+v, %v", got, err)
	}
	for _, want := range []domain.Selection{
		{Mode: domain.ModeOff, Picture: domain.DefaultPicture()},
		{Mode: domain.ModeAnimation, Animation: "rain", Picture: domain.Picture{Brightness: 80, Contrast: 120, Gamma: 130, Saturation: 0, Fit: domain.FitFill}},
	} {
		if err := Save(path, want); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(path); got != want || err != nil {
			t.Errorf("Load() = %+v, %v, want %+v", got, err, want)
		}
	}
	for saved, want := range map[string]domain.Picture{
		`{"mode":"off"}`: domain.DefaultPicture(),
		`{"mode":"off","picture":{"brightness":5,"gamma":130}}`: {Brightness: 100, Contrast: 100, Gamma: 130, Saturation: 100, Fit: domain.FitInside},
	} {
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(path); got.Picture != want || err != nil {
			t.Errorf("Load(%s) = %+v, %v, want picture %+v", saved, got, err, want)
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("Load(broken) = nil error")
	}
}
