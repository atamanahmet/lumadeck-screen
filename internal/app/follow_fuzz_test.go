package app

import (
	"io"
	"strings"
	"testing"
)

func FuzzFollow(f *testing.F) {
	f.Add(state + disc)
	f.Add(fileState + filePosition)
	f.Add(`{"v":1,"id":"2","ok":true,"result":{"data":"eA=="}}` + "\n")
	f.Fuzz(func(t *testing.T, input string) {
		out := &fake{}
		_ = Follow(strings.NewReader(input), io.Discard, out, out, out)
	})
}
