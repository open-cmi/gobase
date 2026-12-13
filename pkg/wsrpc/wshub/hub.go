package wshub

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/open-cmi/gobase/pkg/wsrpc"
)

const (
	writeTimeout = 10 * time.Second
	readTimeout  = 60 * time.Second
)

// ClientInfo describes a connected wsnode client.
type ClientInfo struct {
	NodeID      string `json:"node_id"`
	RemoteAddr  string `json:"remote_addr"`
	ConnectedAt int64  `json:"connected_at"`
}

// EventHandler handles an asynchronous event reported by a wsnode client.
type EventHandler func(nodeID, payload string)

// OnlineHandler handles an online notification from a wsnode client.
type OnlineHandler func(nodeID, payload string)

// NodeConn represents an active WebSocket session for a connected node.
type NodeConn struct {
	NodeID      string
	RemoteAddr  string
	ConnectedAt int64

	conn    *websocket.Conn
	sendCh  chan wsrpc.Packet
	done    chan struct{}
	closeMu sync.Mutex
	closed  bool

	pendingMu sync.Mutex
	pending   map[string]chan wsrpc.Packet
}

// Hub manages all connected wsnode WebSocket sessions.
type Hub struct {
	mu            sync.RWMutex
	clients       map[string]*NodeConn
	onlineMu      sync.RWMutex
	onOnline      []OnlineHandler
	eventMu       sync.RWMutex
	eventHandlers map[string][]EventHandler
	upgrader      websocket.Upgrader
	logger        wsrpc.Logger
}

// HubOption configures a Hub instance.
type HubOption func(*Hub)

// WithLogger sets a custom logger for the Hub.
func WithLogger(l wsrpc.Logger) HubOption {
	return func(h *Hub) {
		if l != nil {
			h.logger = l
		}
	}
}

// NewHub creates a new Hub instance.
func NewHub(opts ...HubOption) *Hub {
	h := &Hub{
		clients:       make(map[string]*NodeConn),
		eventHandlers: make(map[string][]EventHandler),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		logger: wsrpc.NopLogger{},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

func (h *Hub) log() wsrpc.Logger {
	if h != nil && h.logger != nil {
		return h.logger
	}
	return wsrpc.NopLogger{}
}

// HandleWS is a standard http.HandlerFunc that upgrades an HTTP request to a wsnode WebSocket session.
// It extracts node_id from query ("node_id" or "mcode") or header ("X-Node-ID" or "X-Agent-MCode").
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	nodeID := r.URL.Query().Get("node_id")
	if nodeID == "" {
		nodeID = r.URL.Query().Get("mcode")
	}
	if nodeID == "" {
		nodeID = r.Header.Get("X-Node-ID")
	}
	if nodeID == "" {
		nodeID = r.Header.Get("X-Agent-MCode")
	}
	if nodeID == "" {
		http.Error(w, "node_id is required", http.StatusBadRequest)
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log().Errorf("[wsrpc/wshub] upgrade failed for node=%s: %v", nodeID, err)
		return
	}

	h.ServeConn(nodeID, r.RemoteAddr, conn)
}

// ServeConn registers the WebSocket connection and blocks until the session ends.
func (h *Hub) ServeConn(nodeID, remoteAddr string, conn *websocket.Conn) {
	nc := &NodeConn{
		NodeID:      nodeID,
		RemoteAddr:  remoteAddr,
		ConnectedAt: time.Now().Unix(),
		conn:        conn,
		sendCh:      make(chan wsrpc.Packet, 64),
		done:        make(chan struct{}),
		pending:     make(map[string]chan wsrpc.Packet),
	}

	h.register(nc)
	defer h.unregister(nc)

	go nc.writePump()
	nc.readPump(h)
}

// RegisterOnOnline registers a callback invoked asynchronously when a client sends an "online" message.
func (h *Hub) RegisterOnOnline(fn OnlineHandler) {
	h.onlineMu.Lock()
	defer h.onlineMu.Unlock()
	h.onOnline = append(h.onOnline, fn)
}

func (h *Hub) notifyOnline(nodeID, payload string) {
	h.onlineMu.RLock()
	handlers := make([]OnlineHandler, len(h.onOnline))
	copy(handlers, h.onOnline)
	h.onlineMu.RUnlock()

	for _, fn := range handlers {
		fn(nodeID, payload)
	}
}

// RegisterOnEvent registers a callback for client-initiated events of a given action.
func (h *Hub) RegisterOnEvent(action string, fn EventHandler) {
	h.eventMu.Lock()
	defer h.eventMu.Unlock()
	if h.eventHandlers == nil {
		h.eventHandlers = make(map[string][]EventHandler)
	}
	h.eventHandlers[action] = append(h.eventHandlers[action], fn)
}

func (h *Hub) notifyEvent(nodeID, action, payload string) {
	h.eventMu.RLock()
	handlers := make([]EventHandler, len(h.eventHandlers[action]))
	copy(handlers, h.eventHandlers[action])
	h.eventMu.RUnlock()

	for _, fn := range handlers {
		fn(nodeID, payload)
	}
}

func (h *Hub) register(nc *NodeConn) {
	h.mu.Lock()
	if old, ok := h.clients[nc.NodeID]; ok {
		old.Close()
	}
	h.clients[nc.NodeID] = nc
	h.mu.Unlock()
	h.log().Infof("[wsrpc/wshub] node connected: id=%s remote=%s", nc.NodeID, nc.RemoteAddr)
}

func (h *Hub) unregister(nc *NodeConn) {
	h.mu.Lock()
	if cur, ok := h.clients[nc.NodeID]; ok && cur == nc {
		delete(h.clients, nc.NodeID)
	}
	h.mu.Unlock()
	nc.Close()
	h.log().Infof("[wsrpc/wshub] node disconnected: id=%s", nc.NodeID)
}

// Get returns the active NodeConn for the given nodeID.
func (h *Hub) Get(nodeID string) (*NodeConn, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	nc, ok := h.clients[nodeID]
	return nc, ok
}

// ListClients returns metadata for all currently connected nodes.
func (h *Hub) ListClients() []ClientInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := make([]ClientInfo, 0, len(h.clients))
	for _, nc := range h.clients {
		list = append(list, ClientInfo{
			NodeID:      nc.NodeID,
			RemoteAddr:  nc.RemoteAddr,
			ConnectedAt: nc.ConnectedAt,
		})
	}
	return list
}

// Call sends a command to the specified nodeID and waits synchronously for its response.
func (h *Hub) Call(ctx context.Context, nodeID, action, payload string) (string, error) {
	nc, ok := h.Get(nodeID)
	if !ok {
		return "", errors.New("node offline")
	}
	return nc.Call(ctx, action, payload)
}

// Close terminates the connection and unblocks any pending callers.
func (n *NodeConn) Close() {
	n.closeMu.Lock()
	defer n.closeMu.Unlock()
	if n.closed {
		return
	}
	n.closed = true
	close(n.done)
	_ = n.conn.Close()

	n.pendingMu.Lock()
	for id, ch := range n.pending {
		ch <- wsrpc.Packet{RequestID: id, Type: "resp", Error: "node disconnected"}
		delete(n.pending, id)
	}
	n.pendingMu.Unlock()
}

// Call sends a command packet to the node and waits for the matching response packet.
func (n *NodeConn) Call(ctx context.Context, action, payload string) (string, error) {
	reqID := uuid.NewString()
	respCh := make(chan wsrpc.Packet, 1)

	n.pendingMu.Lock()
	n.pending[reqID] = respCh
	n.pendingMu.Unlock()

	defer func() {
		n.pendingMu.Lock()
		delete(n.pending, reqID)
		n.pendingMu.Unlock()
	}()

	pkt := wsrpc.Packet{
		RequestID: reqID,
		Type:      "cmd",
		Action:    action,
		Payload:   payload,
	}

	select {
	case n.sendCh <- pkt:
	case <-n.done:
		return "", errors.New("node already offline")
	case <-ctx.Done():
		return "", ctx.Err()
	}

	select {
	case resp := <-respCh:
		if resp.Error != "" {
			return "", errors.New(resp.Error)
		}
		return resp.Payload, nil
	case <-ctx.Done():
		return "", errors.New("wait node response timeout")
	}
}

func (n *NodeConn) writePump() {
	for {
		select {
		case pkt := <-n.sendCh:
			_ = n.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := n.conn.WriteJSON(pkt); err != nil {
				n.Close()
				return
			}
		case <-n.done:
			return
		}
	}
}

func (n *NodeConn) readPump(h *Hub) {
	_ = n.conn.SetReadDeadline(time.Now().Add(readTimeout))
	for {
		var pkt wsrpc.Packet
		if err := n.conn.ReadJSON(&pkt); err != nil {
			return
		}
		_ = n.conn.SetReadDeadline(time.Now().Add(readTimeout))

		switch pkt.Type {
		case "online":
			h.log().Infof("[wsrpc/wshub] node online notice received: id=%s", n.NodeID)
			go h.notifyOnline(n.NodeID, pkt.Payload)
		case "event":
			go h.notifyEvent(n.NodeID, pkt.Action, pkt.Payload)
		case "ping":
			select {
			case n.sendCh <- wsrpc.Packet{Type: "pong"}:
			default:
			}
		case "resp":
			n.pendingMu.Lock()
			ch, ok := n.pending[pkt.RequestID]
			n.pendingMu.Unlock()
			if ok {
				select {
				case ch <- pkt:
				default:
				}
			}
		}
	}
}
