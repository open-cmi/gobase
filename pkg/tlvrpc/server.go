package tlvrpc

import (
	"errors"
	"net"
	"os"
	"sync"
)

// ServerConfig configures a tlvrpc Server.
type ServerConfig struct {
	Network    string // "tcp" or "unix", default "tcp"
	Address    string // ":30017" or "/tmp/tlvrpc.sock"
	MaxPayload uint32 // default 4MB
	OnAccept   func(c *Client)
}

// Server accepts incoming tlvrpc connections and wraps each in a full-duplex *Client.
type Server struct {
	cfg ServerConfig

	lnMu sync.Mutex
	ln   net.Listener

	handlersMu     sync.RWMutex
	handlers       map[uint16]HandlerFunc
	methodHandlers map[string]MethodHandlerFunc

	clientsMu sync.RWMutex
	clients   map[*Client]struct{}

	stopOnce sync.Once
	stopCh   chan struct{}
}

// NewServer creates a new tlvrpc Server.
func NewServer(cfg ServerConfig) *Server {
	if cfg.Network == "" {
		cfg.Network = "tcp"
	}
	if cfg.MaxPayload == 0 {
		cfg.MaxPayload = DefaultMaxPayload
	}
	return &Server{
		cfg:            cfg,
		handlers:       make(map[uint16]HandlerFunc),
		methodHandlers: make(map[string]MethodHandlerFunc),
		clients:        make(map[*Client]struct{}),
		stopCh:         make(chan struct{}),
	}
}

// RegisterHandler registers a handler applied to all accepted connections.
func (s *Server) RegisterHandler(msgType uint16, fn HandlerFunc) {
	s.handlersMu.Lock()
	s.handlers[msgType] = fn
	s.handlersMu.Unlock()

	s.clientsMu.RLock()
	for c := range s.clients {
		c.RegisterHandler(msgType, fn)
	}
	s.clientsMu.RUnlock()
}

// RegisterMethodHandler registers a ProtocolVersionV2 method handler applied to all accepted connections.
func (s *Server) RegisterMethodHandler(method string, fn MethodHandlerFunc) {
	s.handlersMu.Lock()
	s.methodHandlers[method] = fn
	s.handlersMu.Unlock()

	s.clientsMu.RLock()
	for c := range s.clients {
		c.RegisterMethodHandler(method, fn)
	}
	s.clientsMu.RUnlock()
}

// ListenAndServe starts listening and blocks until Close is called or a fatal accept error occurs.
func (s *Server) ListenAndServe() error {
	if s.cfg.Network == "unix" {
		_ = os.Remove(s.cfg.Address)
	}
	ln, err := net.Listen(s.cfg.Network, s.cfg.Address)
	if err != nil {
		return err
	}
	s.lnMu.Lock()
	s.ln = ln
	s.lnMu.Unlock()

	return s.serve(ln)
}

func (s *Server) serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.stopCh:
				return nil
			default:
				if errors.Is(err, net.ErrClosed) {
					return nil
				}
				return err
			}
		}
		s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	var client *Client
	client = NewConnClient(conn, Config{
		MaxPayload: s.cfg.MaxPayload,
		OnDisconnected: func(error) {
			s.clientsMu.Lock()
			delete(s.clients, client)
			s.clientsMu.Unlock()
		},
	})

	s.handlersMu.RLock()
	for msgType, fn := range s.handlers {
		client.RegisterHandler(msgType, fn)
	}
	for method, fn := range s.methodHandlers {
		client.RegisterMethodHandler(method, fn)
	}
	s.handlersMu.RUnlock()

	s.clientsMu.Lock()
	s.clients[client] = struct{}{}
	s.clientsMu.Unlock()

	if s.cfg.OnAccept != nil {
		go s.cfg.OnAccept(client)
	}
}

// BroadcastPush sends a one-way FlagPush to all currently connected clients.
func (s *Server) BroadcastPush(msgType uint16, payload []byte) {
	s.clientsMu.RLock()
	list := make([]*Client, 0, len(s.clients))
	for c := range s.clients {
		list = append(list, c)
	}
	s.clientsMu.RUnlock()

	for _, c := range list {
		_ = c.Push(msgType, payload)
	}
}

// Close stops listening and closes all active client connections.
func (s *Server) Close() error {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})

	s.lnMu.Lock()
	if s.ln != nil {
		_ = s.ln.Close()
	}
	s.lnMu.Unlock()

	s.clientsMu.RLock()
	list := make([]*Client, 0, len(s.clients))
	for c := range s.clients {
		list = append(list, c)
	}
	s.clientsMu.RUnlock()

	for _, c := range list {
		_ = c.Close()
	}
	return nil
}
