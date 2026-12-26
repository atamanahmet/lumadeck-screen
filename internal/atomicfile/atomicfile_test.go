package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWrite_ReplacesAndKeepsOldOnFailure(t *testing.T) {
	folder := t.TempDir()
	path, temporary := filepath.Join(folder, "f"), filepath.Join(folder, "f.tmp")
	for _, want := range []string{"first content", "new"} {
		if err := Write(temporary, path, []byte(want)); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("content %q, %v, want %q", got, err, want)
		}
	}
	if err := Write(filepath.Join(folder, "missing", "f.tmp"), path, []byte("x")); err == nil {
		t.Fatal("Write() into a missing folder = nil error")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("content %q, %v after a failed write", got, err)
	}
}
