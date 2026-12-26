package control

import (
	"encoding/json"
	"fmt"
)

// Message is a reply or an event line as a client sees it.
type Message struct {
	V      int             `json:"v"`
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
	Event  string          `json:"event"`
}

// Error returns the code and the message.
func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// EncodeRequest encodes a request line. Nil args are left out.
func EncodeRequest(id, cmd string, args any) ([]byte, error) {
	return line(struct {
		V    int    `json:"v"`
		ID   string `json:"id"`
		Cmd  string `json:"cmd"`
		Args any    `json:"args,omitempty"`
	}{version, id, cmd, args})
}

// Decode reads one reply or event line.
func Decode(data []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return Message{}, fmt.Errorf("invalid message: %w", err)
	}
	if m.V != version {
		return Message{}, fmt.Errorf("invalid message: version %d is not supported", m.V)
	}
	return m, nil
}
