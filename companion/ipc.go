package main

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Discord's local RPC protocol: each frame is a little-endian opcode and
// payload length followed by JSON.
const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
)

type Activity struct {
	Details    string      `json:"details,omitempty"`
	State      string      `json:"state,omitempty"`
	Timestamps *Timestamps `json:"timestamps,omitempty"`
	Assets     *Assets     `json:"assets,omitempty"`
	Type       int         `json:"type"`
}

type Timestamps struct {
	Start int64 `json:"start,omitempty"`
}

type Assets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
	SmallImage string `json:"small_image,omitempty"`
	SmallText  string `json:"small_text,omitempty"`
}

// Discord is a lazily connected client that reconnects after Discord restarts.
type Discord struct {
	ClientID string
	dial     func() (io.ReadWriteCloser, error)

	mu   sync.Mutex
	conn io.ReadWriteCloser
}

func NewDiscord(clientID string) *Discord {
	return &Discord{ClientID: clientID, dial: dialDiscord}
}

func writeFrame(w io.Writer, op uint32, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header[0:4], op)
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(body)))
	_, err = w.Write(append(header, body...))
	return err
}

func readFrame(r io.Reader) (uint32, map[string]any, error) {
	header := make([]byte, 8)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(header[0:4])
	size := binary.LittleEndian.Uint32(header[4:8])
	if size > 1<<20 {
		return 0, nil, errors.New("discord frame too large")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	var message map[string]any
	if err := json.Unmarshal(body, &message); err != nil {
		return 0, nil, err
	}
	return op, message, nil
}

func nonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (d *Discord) connectLocked() error {
	if d.conn != nil {
		return nil
	}
	conn, err := d.dial()
	if err != nil {
		return err
	}
	if err := writeFrame(conn, opHandshake, map[string]any{"v": 1, "client_id": d.ClientID}); err != nil {
		conn.Close()
		return err
	}
	op, message, err := readFrame(conn)
	if err != nil {
		conn.Close()
		return err
	}
	if op == opClose || message["evt"] != "READY" {
		conn.Close()
		return fmt.Errorf("discord refused the connection: %v", message["message"])
	}
	d.conn = conn
	return nil
}

// SetActivity shows activity, or clears the status when activity is nil.
func (d *Discord) SetActivity(activity *Activity) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := d.connectLocked(); err != nil {
			return err
		}
		lastErr = d.sendLocked(activity)
		if lastErr == nil {
			return nil
		}
		d.conn.Close()
		d.conn = nil // Discord may have restarted: reconnect once.
	}
	return lastErr
}

func (d *Discord) sendLocked(activity *Activity) error {
	if c, ok := d.conn.(interface{ SetDeadline(time.Time) error }); ok {
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		defer c.SetDeadline(time.Time{})
	}
	payload := map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": nonce(),
		"args":  map[string]any{"pid": os.Getpid(), "activity": activity},
	}
	if err := writeFrame(d.conn, opFrame, payload); err != nil {
		return err
	}
	op, message, err := readFrame(d.conn)
	if err != nil {
		return err
	}
	if op == opClose {
		return fmt.Errorf("discord closed the connection: %v", message["message"])
	}
	if message["evt"] == "ERROR" {
		if data, ok := message["data"].(map[string]any); ok {
			return fmt.Errorf("discord rejected the status: %v", data["message"])
		}
		return errors.New("discord rejected the status")
	}
	return nil
}
