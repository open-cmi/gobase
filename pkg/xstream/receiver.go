package xstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	readersMu sync.RWMutex
	readers   = make(map[string]ReaderFunc)
)

// RegisterReader registers a transport reader for the given method ("tcp", "udp", "file", "zmq", etc.).
func RegisterReader(method string, fn ReaderFunc) {
	readersMu.Lock()
	defer readersMu.Unlock()
	readers[strings.ToLower(strings.TrimSpace(method))] = fn
}

// Receiver listens on a configured xstream channel and dispatches incoming events to registered handlers.
type Receiver struct {
	method  string
	channel string

	mu       sync.RWMutex
	handlers map[string]EventHandler
	logger   Logger
}

// Option configures a Receiver instance.
type Option func(*Receiver)

// WithLogger sets a custom logger for the Receiver.
func WithLogger(l Logger) Option {
	return func(r *Receiver) {
		if l != nil {
			r.logger = l
		}
	}
}

// NewReceiver creates a new Receiver for the given method and channel.
func NewReceiver(method, channel string, opts ...Option) *Receiver {
	r := &Receiver{
		method:   method,
		channel:  channel,
		handlers: make(map[string]EventHandler),
		logger:   NopLogger{},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	return r
}

func (r *Receiver) log() Logger {
	if r != nil && r.logger != nil {
		return r.logger
	}
	return NopLogger{}
}

// RegisterHandler registers an event callback for a specific event name.
func (r *Receiver) RegisterHandler(event string, fn EventHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[event] = fn
}

// Start resolves the transport method and blocks while reading messages until ctx is cancelled.
func (r *Receiver) Start(ctx context.Context) error {
	ch := strings.TrimSpace(r.channel)
	if ch == "" {
		return errors.New("xstream channel is required")
	}
	method := resolveMethod(r.method, ch)

	readersMu.RLock()
	fn, ok := readers[method]
	readersMu.RUnlock()
	if !ok {
		return fmt.Errorf("xstream method %q is not supported (if zmq, rebuild with -tags zmq)", method)
	}

	return fn(ctx, ch, r.dispatch, r.log())
}

func (r *Receiver) dispatch(raw []byte) {
	if len(raw) == 0 {
		return
	}
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		r.log().Errorf("[xstream] unmarshal message failed (%v): %s", err, string(raw))
		return
	}

	r.mu.RLock()
	fn, ok := r.handlers[msg.Event]
	r.mu.RUnlock()
	if ok && fn != nil {
		fn(msg.Event, msg.Content)
	}
}

func resolveMethod(method, channel string) string {
	m := strings.ToLower(strings.TrimSpace(method))
	if m != "" {
		return m
	}
	switch {
	case strings.HasPrefix(channel, "udp://"), strings.HasPrefix(channel, "unixgram://"):
		return "udp"
	case strings.HasPrefix(channel, "tcp://"), strings.HasPrefix(channel, "unix://"):
		return "tcp"
	case strings.HasPrefix(channel, "file://"):
		return "file"
	default:
		return "udp"
	}
}
