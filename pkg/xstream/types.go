package xstream

import (
	"context"
	"encoding/json"
)

// Config defines the xstream transport configuration.
//
// Supported Method & Channel formats:
//   - "tcp":  "tcp://127.0.0.1:25567", "127.0.0.1:25567", or "unix:///tmp/xstream.sock" (stream, newline-delimited JSON)
//   - "udp":  "udp://127.0.0.1:25567", "127.0.0.1:25567", or "unix:///tmp/xstream.sock" (datagram)
//   - "file": "file:///var/log/nte_event.log" or "/var/log/nte_event.log" (tail -F)
//   - "zmq":  "tcp://127.0.0.1:25567" or "ipc:///tmp/xstream.sock" (requires -tags zmq)
type Config struct {
	Method  string `json:"method,omitempty"`
	Channel string `json:"channel,omitempty"`
}

// Message represents the JSON envelope received from an xstream sender (e.g. xsink).
type Message struct {
	Event   string          `json:"event"`
	Content json.RawMessage `json:"content"`
}

// EventHandler handles a decoded xstream event.
type EventHandler func(event string, content json.RawMessage)

// ReaderFunc runs a transport reader loop until ctx is cancelled or a fatal error occurs.
type ReaderFunc func(ctx context.Context, channel string, onMessage func(raw []byte), log Logger) error
