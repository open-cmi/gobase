package wsnode

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/open-cmi/gobase/pkg/wsrpc"
)

const (
	defaultHeartbeatInterval = 20 * time.Second
	defaultWriteTimeout      = 10 * time.Second
	defaultReadTimeout       = 60 * time.Second
	defaultMaxBackoff        = 30 * time.Second
)

// ActionHandler processes an incoming server command payload and returns a string result.
type ActionHandler func(payload string) (string, error)

// Options configures a wsnode client instance.
type Options struct {
	NodeID            string
	Headers           http.Header            // Optional extra HTTP headers sent during WebSocket handshake
	EndpointFunc      func() (string, error) // Called on each reconnect attempt to resolve ws:// or wss:// URL
	OnConnected       func(n *Node)          // Optional hook invoked once a session is ready
	HeartbeatInterval time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	TLSConfig         *tls.Config  // Optional; defaults to InsecureSkipVerify=true when nil
	Logger            wsrpc.Logger // Optional; defaults to wsrpc.NopLogger{}
}

// Node manages a persistent, auto-reconnecting bidirectional WebSocket session to wshub.
type Node struct {
	opts      Options
	actionsMu sync.RWMutex
	actions   map[string]ActionHandler

	activeMu   sync.RWMutex
	activeSend chan wsrpc.Packet
	activeDone chan struct{}
}

// NewNode creates a new wsnode client with the given options.
func NewNode(opts Options) *Node {
	if opts.HeartbeatInterval <= 0 {
		opts.HeartbeatInterval = defaultHeartbeatInterval
	}
	if opts.ReadTimeout <= 0 {
		opts.ReadTimeout = defaultReadTimeout
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = defaultWriteTimeout
	}
	if opts.TLSConfig == nil {
		opts.TLSConfig = &tls.Config{InsecureSkipVerify: true}
	}
	if opts.Logger == nil {
		opts.Logger = wsrpc.NopLogger{}
	}
	return &Node{
		opts:    opts,
		actions: make(map[string]ActionHandler),
	}
}

func (n *Node) log() wsrpc.Logger {
	if n != nil && n.opts.Logger != nil {
		return n.opts.Logger
	}
	return wsrpc.NopLogger{}
}

// RegisterAction registers a command handler for a given action name.
func (n *Node) RegisterAction(action string, handler ActionHandler) {
	n.actionsMu.Lock()
	defer n.actionsMu.Unlock()
	n.actions[action] = handler
}

func (n *Node) dispatchAction(action, payload string) (string, error) {
	n.actionsMu.RLock()
	handler, ok := n.actions[action]
	n.actionsMu.RUnlock()
	if !ok {
		return "", fmt.Errorf("unknown action: %s", action)
	}
	return handler(payload)
}

// SendEvent asynchronously pushes a client-initiated event to wshub over the active session.
func (n *Node) SendEvent(action, payload string) error {
	return n.sendPacket(wsrpc.Packet{
		Type:    "event",
		Action:  action,
		Payload: payload,
	})
}

// SendOnline notifies wshub that the node is online and ready to receive full config pushes.
func (n *Node) SendOnline(payload string) error {
	return n.sendPacket(wsrpc.Packet{
		Type:    "online",
		Payload: payload,
	})
}

func (n *Node) sendPacket(pkt wsrpc.Packet) error {
	n.activeMu.RLock()
	ch := n.activeSend
	done := n.activeDone
	n.activeMu.RUnlock()

	if ch == nil || done == nil {
		return errors.New("wsnode not connected")
	}

	select {
	case ch <- pkt:
		return nil
	case <-done:
		return errors.New("wsnode session closed")
	default:
		return errors.New("wsnode send queue full")
	}
}

// Start runs the reconnect loop until ctx is cancelled.
func (n *Node) Start(ctx context.Context) error {
	if n.opts.NodeID == "" {
		return errors.New("node_id is required")
	}
	if n.opts.EndpointFunc == nil {
		return errors.New("endpoint_func is required")
	}

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		wsURL, err := n.opts.EndpointFunc()
		if err != nil || strings.TrimSpace(wsURL) == "" {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
			}
			continue
		}

		n.log().Infof("[wsrpc/wsnode] connecting to %s", wsURL)
		connectedAt := time.Now()
		err = n.runSession(ctx, wsURL)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n.log().Warnf("[wsrpc/wsnode] disconnected (%v), reconnecting...", err)

		if time.Since(connectedAt) > time.Minute {
			backoff = time.Second
		} else {
			backoff *= 2
			if backoff > defaultMaxBackoff {
				backoff = defaultMaxBackoff
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
	}
}

func (n *Node) runSession(ctx context.Context, wsURL string) error {
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		TLSClientConfig:  n.opts.TLSConfig,
	}
	header := http.Header{}
	for k, vals := range n.opts.Headers {
		for _, v := range vals {
			header.Add(k, v)
		}
	}
	header.Set("X-Node-ID", n.opts.NodeID)

	conn, _, err := dialer.DialContext(ctx, wsURL, header)
	if err != nil {
		return err
	}
	defer conn.Close()
	n.log().Infof("[wsrpc/wsnode] connected to wshub: id=%s", n.opts.NodeID)

	sendCh := make(chan wsrpc.Packet, 64)
	done := make(chan struct{})

	n.activeMu.Lock()
	n.activeSend = sendCh
	n.activeDone = done
	n.activeMu.Unlock()

	var closeOnce sync.Once
	closeDone := func() {
		closeOnce.Do(func() {
			n.activeMu.Lock()
			if n.activeSend == sendCh {
				n.activeSend = nil
				n.activeDone = nil
			}
			n.activeMu.Unlock()
			close(done)
			_ = conn.Close()
		})
	}
	defer closeDone()

	go func() {
		select {
		case <-ctx.Done():
			closeDone()
		case <-done:
		}
	}()

	go func() {
		ticker := time.NewTicker(n.opts.HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case pkt := <-sendCh:
				_ = conn.SetWriteDeadline(time.Now().Add(n.opts.WriteTimeout))
				if err := conn.WriteJSON(pkt); err != nil {
					closeDone()
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(n.opts.WriteTimeout))
				if err := conn.WriteJSON(wsrpc.Packet{Type: "ping"}); err != nil {
					closeDone()
					return
				}
			case <-done:
				return
			}
		}
	}()

	if n.opts.OnConnected != nil {
		go n.opts.OnConnected(n)
	}

	_ = conn.SetReadDeadline(time.Now().Add(n.opts.ReadTimeout))
	for {
		var pkt wsrpc.Packet
		if err := conn.ReadJSON(&pkt); err != nil {
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(n.opts.ReadTimeout))

		switch pkt.Type {
		case "pong":
			// Heartbeat acknowledged
		case "cmd":
			go func(p wsrpc.Packet) {
				out, execErr := n.dispatchAction(p.Action, p.Payload)
				resp := wsrpc.Packet{
					RequestID: p.RequestID,
					Type:      "resp",
					Action:    p.Action,
					Payload:   out,
				}
				if execErr != nil {
					resp.Error = execErr.Error()
				}
				select {
				case sendCh <- resp:
				case <-done:
				}
			}(pkt)
		}
	}
}
