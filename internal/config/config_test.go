package config

import "testing"

func TestParse_DefaultsTheSocket(t *testing.T) {
	got, err := Parse([]byte(`{"dc_pin":1,"reset_pin":2}`), "/run/user/1000")
	if err != nil {
		t.Fatal(err)
	}
	if want := "/run/user/1000/lumadeck/player.sock"; got.SocketPath != want {
		t.Errorf("socket %q, want %q", got.SocketPath, want)
	}
}

func TestParse_RefusesBadConfigs(t *testing.T) {
	for _, text := range []string{
		`{}`,
		`{"dc_pin":1}`,
		`{"dc_pin":"1","reset_pin":2}`,
		`{"dc_pin":-1,"reset_pin":2}`,
		`{"dc_pin":1,"reset_pin":2,"rotation":45}`,
		`{"dc_pin":1,"reset_pin":2,"spi_mode":4}`,
		`{"dc_pin":1,"reset_pin":2,"colour":1}`,
		`{"dc_pin":1,"reset_pin":2} x`,
		`[]`,
	} {
		if _, err := Parse([]byte(text), "/r"); err == nil {
			t.Errorf("Parse(%s) = nil error", text)
		}
	}
}
