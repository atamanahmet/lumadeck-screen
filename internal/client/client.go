// Package client calls the screen service over its control socket.
package client

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/control"
)

const callLimit = 30 * time.Second

// Client is one connection. It is not safe for concurrent use.
type Client struct {
	connection net.Conn
	reader     *bufio.Reader
	sent       int
}

// Dial connects to the control socket.
func Dial(ctx context.Context, path string) (*Client, error) {
	var dialer net.Dialer
	connection, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("connect to the screen service: %w", err)
	}
	return &Client{connection: connection, reader: bufio.NewReaderSize(connection, control.MaxLine)}, nil
}

// Close ends the connection.
func (c *Client) Close() error {
	return c.connection.Close()
}

// State returns the screen state.
func (c *Client) State() (control.ScreenState, error) {
	var state control.ScreenState
	return state, c.call("screen.state", nil, &state)
}

// SetMode changes what the panel shows.
func (c *Client) SetMode(mode string) error {
	return c.call("screen.set_mode", map[string]string{"mode": mode}, nil)
}

// SetPicture changes the picture settings.
func (c *Client) SetPicture(settings control.Picture) error {
	return c.call("screen.set_picture", settings, nil)
}

// Animations lists the installed animations.
func (c *Client) Animations() ([]control.Animation, error) {
	var list control.AnimationList
	return list.Animations, c.call("anim.list", nil, &list)
}

// Select picks the animation to play.
func (c *Client) Select(name string) error {
	return c.call("anim.select", map[string]string{"name": name}, nil)
}

// Remove deletes an animation.
func (c *Client) Remove(name string) error {
	return c.call("anim.remove", map[string]string{"name": name}, nil)
}

// Install uploads an animation in chunks.
func (c *Client) Install(name string, data []byte) error {
	sum := sha256.Sum256(data)
	var begun struct {
		Upload    string `json:"upload"`
		ChunkSize int    `json:"chunk_size"`
	}
	err := c.call("anim.upload_begin", map[string]any{"name": name, "size": len(data), "sha256": hex.EncodeToString(sum[:])}, &begun)
	if err != nil {
		return err
	}
	if begun.ChunkSize <= 0 || begun.ChunkSize > control.MaxLine/2 {
		return errors.New("the service sent a chunk size that cannot be used")
	}
	for offset := 0; offset < len(data); offset += begun.ChunkSize {
		chunk := data[offset:min(offset+begun.ChunkSize, len(data))]
		if err := c.call("anim.upload_chunk", map[string]any{"upload": begun.Upload, "offset": offset, "data": chunk}, nil); err != nil {
			return err
		}
	}
	return c.call("anim.upload_end", map[string]string{"upload": begun.Upload}, nil)
}

// call sends one request and waits for its reply. A failed reply is returned as *control.Error.
func (c *Client) call(cmd string, args, result any) error {
	c.sent++
	id := strconv.Itoa(c.sent)
	request, err := control.EncodeRequest(id, cmd, args)
	if err != nil {
		return err
	}
	if err := c.connection.SetDeadline(time.Now().Add(callLimit)); err != nil {
		return fmt.Errorf("set time limit: %w", err)
	}
	if _, err := c.connection.Write(request); err != nil {
		return fmt.Errorf("send %s: %w", cmd, err)
	}
	for {
		line, err := c.reader.ReadSlice('\n')
		if err != nil {
			return fmt.Errorf("read reply to %s: %w", cmd, err)
		}
		reply, err := control.Decode(line)
		if err != nil {
			return err
		}
		if reply.Event != "" || reply.ID != id {
			continue
		}
		if !reply.OK {
			if reply.Error == nil {
				return fmt.Errorf("%s failed without a reason", cmd)
			}
			return reply.Error
		}
		if result == nil {
			return nil
		}
		if err := json.Unmarshal(reply.Result, result); err != nil {
			return fmt.Errorf("read result of %s: %w", cmd, err)
		}
		return nil
	}
}
