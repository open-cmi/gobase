package tlvrpc

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	ProtocolVersionV1 uint8 = 1
	ProtocolVersionV2 uint8 = 2
	ProtocolVersion   uint8 = ProtocolVersionV1

	FlagRequest  uint8 = 0
	FlagResponse uint8 = 1
	FlagPush     uint8 = 2
	FlagPing     uint8 = 3
	FlagPong     uint8 = 4

	HeaderSize          = 12
	DefaultMaxPayload   = 4 * 1024 * 1024
	DefaultPingInterval = 20 * time.Second
)

var (
	ErrNotConnected = errors.New("tlvrpc: not connected")
	ErrClosed       = errors.New("tlvrpc: connection closed")
	ErrPayloadLarge = errors.New("tlvrpc: payload too large")
)

// Header is the 12-byte big-endian frame header:
// Type(2B) | Flags(1B) | Ver(1B) | Seq(4B) | Len(4B).
type Header struct {
	Type  uint16
	Flags uint8
	Ver   uint8
	Seq   uint32
	Len   uint32
}

// HandlerFunc handles incoming Request or Push frames.
// For FlagRequest, the returned bytes are sent back as FlagResponse with the same Seq.
// For FlagPush, the return value is ignored.
type HandlerFunc func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error)

type Config struct {
	Name           string
	Network        string        // "tcp" or "unix", default "tcp"
	Address        string        // "host:port" or unix socket path
	DialTimeout    time.Duration // default 3s
	PingInterval   time.Duration // default 20s; <0 disables heartbeat
	MaxPayload     uint32        // default 4MB
	OnConnected    func()
	OnDisconnected func(error)
}

type response struct {
	version uint8
	data    []byte
	err     error
}

// Client is a full-duplex TLV RPC client supporting bidirectional Call, Push, and Handler.
type Client struct {
	cfg Config

	connMu     sync.RWMutex
	conn       net.Conn
	connected  bool
	lastActive time.Time

	writeMu sync.Mutex

	seq        uint32
	pendingMu  sync.Mutex
	pending    map[uint32]chan response
	handlersMu sync.RWMutex
	handlers   map[uint16]HandlerFunc

	stopOnce sync.Once
	stopCh   chan struct{}
}

// NewClient creates a managed Client that dials cfg.Address and auto-reconnects when Start() is called.
func NewClient(cfg Config) *Client {
	if cfg.Network == "" {
		cfg.Network = "tcp"
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 3 * time.Second
	}
	if cfg.PingInterval == 0 {
		cfg.PingInterval = DefaultPingInterval
	}
	if cfg.MaxPayload == 0 {
		cfg.MaxPayload = DefaultMaxPayload
	}
	return &Client{
		cfg:      cfg,
		pending:  make(map[uint32]chan response),
		handlers: make(map[uint16]HandlerFunc),
		stopCh:   make(chan struct{}),
	}
}

// NewConnClient wraps an already-established net.Conn (e.g. from net.Listener.Accept)
// and immediately starts its readLoop.
func NewConnClient(conn net.Conn, cfg Config) *Client {
	c := NewClient(cfg)
	c.conn = conn
	c.connected = true
	c.lastActive = time.Now()
	go c.readLoop(conn)
	return c
}

// RegisterHandler registers a handler for incoming FlagRequest / FlagPush of msgType.
func (c *Client) RegisterHandler(msgType uint16, fn HandlerFunc) {
	c.handlersMu.Lock()
	c.handlers[msgType] = fn
	c.handlersMu.Unlock()
}

// IsConnected reports whether the underlying connection is active.
func (c *Client) IsConnected() bool {
	c.connMu.RLock()
	defer c.connMu.RUnlock()
	return c.connected && c.conn != nil
}

// Start begins the background connect/reconnect and heartbeat loop.
func (c *Client) Start() {
	go c.maintainConnection()
}

// Close shuts down the client, closes the active connection, and wakes all pending Calls.
func (c *Client) Close() error {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
	c.closeConn(ErrClosed)
	return nil
}

// Call sends a FlagRequest and waits for the matching FlagResponse or ctx cancellation.
// For ProtocolVersionV2 responses, it unwraps {"ret":0,"msg":"","data":...} and returns data or msg as error.
func (c *Client) Call(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
	resp, err := c.callFrame(ctx, msgType, FlagRequest, payload)
	if err != nil {
		return nil, err
	}
	if resp.version == ProtocolVersionV2 {
		var v2 struct {
			Ret  int             `json:"ret"`
			Msg  string          `json:"msg,omitempty"`
			Data json.RawMessage `json:"data,omitempty"`
		}
		if err := json.Unmarshal(resp.data, &v2); err != nil {
			return nil, err
		}
		if v2.Ret != 0 {
			return nil, errors.New(v2.Msg)
		}
		return v2.Data, nil
	}
	return resp.data, nil
}

func (c *Client) ping(ctx context.Context) error {
	_, err := c.callFrame(ctx, 0, FlagPing, nil)
	return err
}

func (c *Client) callFrame(ctx context.Context, msgType uint16, flags uint8, payload []byte) (response, error) {
	if uint32(len(payload)) > c.cfg.MaxPayload {
		return response{}, ErrPayloadLarge
	}

	seq := atomic.AddUint32(&c.seq, 1)
	ch := make(chan response, 1)

	c.pendingMu.Lock()
	c.pending[seq] = ch
	c.pendingMu.Unlock()

	if err := c.writeFrame(msgType, flags, seq, payload); err != nil {
		c.removePending(seq)
		return response{}, err
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return response{}, ErrClosed
		}
		return resp, resp.err
	case <-ctx.Done():
		c.removePending(seq)
		return response{}, ctx.Err()
	}
}

// Push sends a one-way FlagPush frame without waiting for a response.
func (c *Client) Push(msgType uint16, payload []byte) error {
	if uint32(len(payload)) > c.cfg.MaxPayload {
		return ErrPayloadLarge
	}
	return c.writeFrame(msgType, FlagPush, 0, payload)
}

func (c *Client) removePending(seq uint32) {
	c.pendingMu.Lock()
	delete(c.pending, seq)
	c.pendingMu.Unlock()
}

func (c *Client) failAllPending() {
	c.pendingMu.Lock()
	for seq, ch := range c.pending {
		close(ch)
		delete(c.pending, seq)
	}
	c.pendingMu.Unlock()
}

func (c *Client) writeFrame(msgType uint16, flags uint8, seq uint32, payload []byte) error {
	c.connMu.RLock()
	conn := c.conn
	connected := c.connected
	c.connMu.RUnlock()

	if !connected || conn == nil {
		return ErrNotConnected
	}

	frame := make([]byte, HeaderSize+len(payload))
	binary.BigEndian.PutUint16(frame[0:2], msgType)
	frame[2] = flags
	frame[3] = ProtocolVersion
	binary.BigEndian.PutUint32(frame[4:8], seq)
	binary.BigEndian.PutUint32(frame[8:12], uint32(len(payload)))
	copy(frame[HeaderSize:], payload)

	c.writeMu.Lock()
	err := writeFull(conn, frame)
	c.writeMu.Unlock()
	if err != nil {
		c.closeConn(err)
		return err
	}

	c.connMu.Lock()
	c.lastActive = time.Now()
	c.connMu.Unlock()
	return nil
}

func writeFull(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

func (c *Client) readLoop(conn net.Conn) {
	hdrBuf := make([]byte, HeaderSize)
	for {
		if _, err := io.ReadFull(conn, hdrBuf); err != nil {
			c.closeConn(err)
			return
		}

		hdr := Header{
			Type:  binary.BigEndian.Uint16(hdrBuf[0:2]),
			Flags: hdrBuf[2],
			Ver:   hdrBuf[3],
			Seq:   binary.BigEndian.Uint32(hdrBuf[4:8]),
			Len:   binary.BigEndian.Uint32(hdrBuf[8:12]),
		}

		if hdr.Len > c.cfg.MaxPayload {
			c.closeConn(fmt.Errorf("%w: %d", ErrPayloadLarge, hdr.Len))
			return
		}

		var payload []byte
		if hdr.Len > 0 {
			payload = make([]byte, hdr.Len)
			if _, err := io.ReadFull(conn, payload); err != nil {
				c.closeConn(err)
				return
			}
		}

		c.connMu.Lock()
		c.lastActive = time.Now()
		c.connMu.Unlock()

		c.dispatch(hdr, payload)
	}
}

func (c *Client) dispatch(hdr Header, payload []byte) {
	switch hdr.Flags {
	case FlagResponse, FlagPong:
		c.pendingMu.Lock()
		ch, ok := c.pending[hdr.Seq]
		if ok {
			delete(c.pending, hdr.Seq)
		}
		c.pendingMu.Unlock()
		if ok {
			ch <- response{version: hdr.Ver, data: payload}
		}
	case FlagPing:
		go func() {
			_ = c.writeFrame(hdr.Type, FlagPong, hdr.Seq, nil)
		}()
	case FlagRequest, FlagPush:
		c.handlersMu.RLock()
		fn := c.handlers[hdr.Type]
		c.handlersMu.RUnlock()
		if fn == nil {
			return
		}
		go func() {
			resp, err := fn(context.Background(), hdr.Type, payload)
			if hdr.Flags == FlagRequest && err == nil {
				_ = c.writeFrame(hdr.Type, FlagResponse, hdr.Seq, resp)
			}
		}()
	}
}

func (c *Client) closeConn(reason error) {
	c.connMu.Lock()
	wasConnected := c.connected
	conn := c.conn
	c.conn = nil
	c.connected = false
	c.connMu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	c.failAllPending()
	if wasConnected && c.cfg.OnDisconnected != nil {
		go c.cfg.OnDisconnected(reason)
	}
}

func (c *Client) tryConnect() {
	if c.cfg.Address == "" {
		return
	}
	conn, err := net.DialTimeout(c.cfg.Network, c.cfg.Address, c.cfg.DialTimeout)
	if err != nil {
		return
	}
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(5 * time.Second)
	}

	c.connMu.Lock()
	c.conn = conn
	c.connected = true
	c.lastActive = time.Now()
	c.connMu.Unlock()

	go c.readLoop(conn)
	if c.cfg.OnConnected != nil {
		go c.cfg.OnConnected()
	}
}

func (c *Client) maintainConnection() {
	c.tryConnect()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.connMu.RLock()
			connected := c.connected && c.conn != nil
			idle := time.Since(c.lastActive)
			c.connMu.RUnlock()

			if !connected {
				c.tryConnect()
			} else if c.cfg.PingInterval > 0 && idle >= c.cfg.PingInterval {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err := c.ping(ctx)
				cancel()
				if err != nil {
					c.closeConn(err)
				}
			}
		}
	}
}
