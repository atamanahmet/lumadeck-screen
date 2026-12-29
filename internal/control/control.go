// Package control is the wire format of docs/screen-protocol.md.
package control

import (
	"encoding/json"
	"fmt"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
)

const (
	version = 1
	// MaxLine is the longest line either side accepts.
	MaxLine = 256 * 1024
)

// Error codes. Clients match on these, never on messages.
const (
	CodeBadRequest         = "bad_request"
	CodeUnsupportedVersion = "unsupported_version"
	CodeUnknownCommand     = "unknown_command"
	CodeInvalidArgs        = "invalid_args"
	CodeUnavailable        = "unavailable"
	CodeNotFound           = "not_found"
	CodeAlreadyExists      = "already_exists"
	CodeTooLarge           = "too_large"
	CodeNoSpace            = "no_space"
	CodeBusy               = "busy"
	CodeBadAnimation       = "bad_animation"
	CodeInternal           = "internal"
)

// Error is the error of a failed reply or of the screen state.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Request is a checked request line.
type Request struct {
	ID   string
	Cmd  string
	Args json.RawMessage
}

// Parse checks one request line. On failure the request holds the id when the line had one.
func Parse(line []byte) (Request, *Error) {
	var raw struct {
		V    int             `json:"v"`
		ID   string          `json:"id"`
		Cmd  string          `json:"cmd"`
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal(line, &raw); err != nil {
		return Request{}, &Error{CodeBadRequest, "invalid JSON"}
	}
	request := Request{ID: raw.ID, Cmd: raw.Cmd, Args: raw.Args}
	switch {
	case raw.ID == "" || raw.V == 0 || raw.Cmd == "":
		return request, &Error{CodeBadRequest, "v, id and cmd are required"}
	case raw.V != version:
		return request, &Error{CodeUnsupportedVersion, "only version 1 is supported"}
	}
	return request, nil
}

// OK encodes a successful reply. A nil result becomes an empty object.
func OK(id string, result any) ([]byte, error) {
	if result == nil {
		result = struct{}{}
	}
	return line(struct {
		V      int    `json:"v"`
		ID     string `json:"id"`
		OK     bool   `json:"ok"`
		Result any    `json:"result"`
	}{version, id, true, result})
}

// Fail encodes a failed reply. An empty id is sent as null.
func Fail(id string, failure *Error) ([]byte, error) {
	var sent *string
	if id != "" {
		sent = &id
	}
	return line(struct {
		V     int     `json:"v"`
		ID    *string `json:"id"`
		OK    bool    `json:"ok"`
		Error *Error  `json:"error"`
	}{version, sent, false, failure})
}

// Event encodes an event line.
func Event(name string, data any) ([]byte, error) {
	return line(struct {
		V     int    `json:"v"`
		Event string `json:"event"`
		Data  any    `json:"data"`
	}{version, name, data})
}

// ScreenState is the screen state on the wire.
type ScreenState struct {
	Mode      domain.Mode       `json:"mode"`
	Showing   domain.Showing    `json:"showing"`
	Animation *string           `json:"animation"`
	Player    domain.PlayerLink `json:"player"`
	Error     *Error            `json:"error"`
	Picture   Picture           `json:"picture"`
}

// Picture is the picture settings on the wire.
type Picture struct {
	Brightness int        `json:"brightness"`
	Contrast   int        `json:"contrast"`
	Gamma      int        `json:"gamma"`
	Saturation int        `json:"saturation"`
	Fit        domain.Fit `json:"fit,omitempty"`
}

// State converts a screen state to its wire form.
func State(state domain.ScreenState) ScreenState {
	wire := ScreenState{Mode: state.Mode, Showing: state.Showing, Player: state.Player, Picture: Picture(state.Picture)}
	if state.Animation != "" {
		wire.Animation = &state.Animation
	}
	if state.Problem != (domain.Problem{}) {
		wire.Error = &Error{Code: state.Problem.Code, Message: state.Problem.Message}
	}
	return wire
}

// Animation is one installed animation on the wire.
type Animation struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Frames     int    `json:"frames"`
	DurationMS int64  `json:"duration_ms"`
}

// AnimationList is the list of installed animations on the wire.
type AnimationList struct {
	Animations []Animation `json:"animations"`
}

// FromAnimation converts an animation to its wire form.
func FromAnimation(a domain.Animation) Animation {
	return Animation{Name: a.Name, Size: a.Size, Frames: a.Frames, DurationMS: a.Duration.Milliseconds()}
}

// Animations converts a list to its wire form.
func Animations(list []domain.Animation) AnimationList {
	wire := AnimationList{Animations: make([]Animation, 0, len(list))}
	for _, a := range list {
		wire.Animations = append(wire.Animations, FromAnimation(a))
	}
	return wire
}

func line(message any) ([]byte, error) {
	encoded, err := json.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("encode message: %w", err)
	}
	return append(encoded, '\n'), nil
}
