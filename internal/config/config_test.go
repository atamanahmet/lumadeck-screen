package config

import "testing"

func TestParse_DefaultsTheSocket(t *testing.T) {
	got, err := Parse([]byte(`{"dc_pin":24,"reset_pin":25}`), "/run/user/1000", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if want := "/run/user/1000/lumadeck/player.sock"; got.SocketPath != want {
		t.Errorf("socket %q, want %q", got.SocketPath, want)
	}
	if want := "/home/u/Music"; got.Music != want {
		t.Errorf("music %q, want %q", got.Music, want)
	}
}

func TestParse_PlayerIsOptional(t *testing.T) {
	got, err := Parse([]byte(`{"dc_pin":24,"reset_pin":25,"player":false,"control_socket_path":"/s"}`), "", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if got.Player || got.ControlPath != "/s" || got.StatePath != "/home/u/.local/share/lumadeck/screen-state.json" {
		t.Errorf("got %+v", got)
	}
}

func TestParse_RefusesBadConfigs(t *testing.T) {
	for _, text := range []string{
		`{}`,
		`{"dc_pin":24}`,
		`{"dc_pin":"24","reset_pin":25}`,
		`{"dc_pin":-1,"reset_pin":25}`,
		`{"dc_pin":24,"reset_pin":25,"rotation":45}`,
		`{"dc_pin":24,"reset_pin":25,"spi_mode":4}`,
		`{"dc_pin":24,"reset_pin":25,"colour":1}`,
		`{"dc_pin":24,"reset_pin":25} x`,
		`[]`,
		`{"dc_pin":24,"reset_pin":25,"spi_speed_hz":80000000}`,
		`{"dc_pin":14,"reset_pin":25}`,
		`{"dc_pin":24,"reset_pin":20}`,
		`{"dc_pin":18,"reset_pin":25}`,
		`{"dc_pin":24,"reset_pin":10}`,
		`{"dc_pin":24,"reset_pin":24}`,
		`{"dc_pin":24,"reset_pin":25,"backlight_pin":28}`,
		`{"dc_pin":24,"reset_pin":25,"spi_port":1}`,
	} {
		if _, err := Parse([]byte(text), "/r", "/h"); err == nil {
			t.Errorf("Parse(%s) = nil error", text)
		}
	}
}
