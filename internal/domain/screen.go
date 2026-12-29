package domain

// Mode is what the user wants on the panel.
type Mode string

// The modes of the screen protocol.
const (
	ModeAuto       Mode = "auto"
	ModeNowPlaying Mode = "now_playing"
	ModeAnimation  Mode = "animation"
	ModeOff        Mode = "off"
)

// Valid tells whether m is a known mode.
func (m Mode) Valid() bool {
	switch m {
	case ModeAuto, ModeNowPlaying, ModeAnimation, ModeOff:
		return true
	}
	return false
}

// Showing is what is on the panel now.
type Showing string

// The values of Showing.
const (
	ShowingNowPlaying Showing = "now_playing"
	ShowingAnimation  Showing = "animation"
	ShowingIdle       Showing = "idle"
	ShowingMessage    Showing = "message"
	ShowingOff        Showing = "off"
)

// PlayerLink is the state of the connection to the player.
type PlayerLink string

// The values of PlayerLink.
const (
	PlayerDisabled    PlayerLink = "disabled"
	PlayerConnected   PlayerLink = "connected"
	PlayerUnreachable PlayerLink = "unreachable"
)

// Problem is why the player cannot be shown. The zero value means no problem.
type Problem struct {
	Code    string
	Message string
}

// ScreenState is the whole state of the screen.
type ScreenState struct {
	Mode      Mode
	Showing   Showing
	Animation string
	Player    PlayerLink
	Problem   Problem
	Picture   Picture
}
