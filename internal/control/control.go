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
}

// State converts a screen state to its wire form.
func State(state domain.ScreenState) ScreenState {
	wire := ScreenState{Mode: state.Mode, Showing: state.Showing, Player: state.Player}
	if state.Problem != (domain.Problem{}) {
		wire.Error = &Error{Code: state.Problem.Code, Message: state.Problem.Message}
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
