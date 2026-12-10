package tlvrpc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBidirectionalCallAndPush(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	a := NewConnClient(c1, Config{Name: "A"})
	b := NewConnClient(c2, Config{Name: "B"})
	defer a.Close()
	defer b.Close()

	// B handles A->B requests (type 0x01)
	b.RegisterHandler(0x01, func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
		return append([]byte("b-ack:"), payload...), nil
	})

	// A handles B->A requests (type 0x02)
	a.RegisterHandler(0x02, func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
		return append([]byte("a-ack:"), payload...), nil
	})

	// A handles B->A push (type 0x03)
	pushCh := make(chan string, 1)
	a.RegisterHandler(0x03, func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
		pushCh <- string(payload)
		return nil, nil
	})

	// Concurrent bidirectional Calls
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		resp, err := a.Call(ctx, 0x01, []byte("hello-b"))
		if err != nil {
			t.Errorf("a.Call failed: %v", err)
			return
		}
		if string(resp) != "b-ack:hello-b" {
			t.Errorf("unexpected a.Call resp: %q", resp)
		}
	}()
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		resp, err := b.Call(ctx, 0x02, []byte("hello-a"))
		if err != nil {
			t.Errorf("b.Call failed: %v", err)
			return
		}
		if string(resp) != "a-ack:hello-a" {
			t.Errorf("unexpected b.Call resp: %q", resp)
		}
	}()
	wg.Wait()

	// B -> A one-way Push
	if err := b.Push(0x03, []byte("notify-a")); err != nil {
		t.Fatalf("b.Push failed: %v", err)
	}
	select {
	case got := <-pushCh:
		if got != "notify-a" {
			t.Fatalf("unexpected push: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for push")
	}
}

func TestCallTimeoutAndDisconnect(t *testing.T) {
	c1, c2 := net.Pipe()
	a := NewConnClient(c1, Config{Name: "A"})
	b := NewConnClient(c2, Config{Name: "B"})
	defer a.Close()

	// B does not register handler -> A's Call should time out
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := a.Call(ctx, 0x10, []byte("ping"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	// Disconnect B while A has an in-flight Call -> A should wake up with ErrClosed
	errCh := make(chan error, 1)
	go func() {
		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel2()
		_, e := a.Call(ctx2, 0x10, []byte("ping"))
		errCh <- e
	}()
	time.Sleep(20 * time.Millisecond)
	_ = b.Close()

	select {
	case e := <-errCh:
		if !errors.Is(e, ErrClosed) {
			t.Fatalf("expected ErrClosed, got %v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending Call did not wake up on disconnect")
	}
}

func TestServerBidirectional(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(ServerConfig{})
	srv.RegisterHandler(0x01, func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
		return append([]byte("srv:"), payload...), nil
	})
	go func() { _ = srv.serve(ln) }()
	defer srv.Close()

	pushCh := make(chan string, 1)
	cli := NewClient(Config{Address: ln.Addr().String()})
	cli.RegisterHandler(0x02, func(ctx context.Context, msgType uint16, payload []byte) ([]byte, error) {
		pushCh <- string(payload)
		return nil, nil
	})
	cli.Start()
	defer cli.Close()

	// Wait for connection
	deadline := time.Now().Add(2 * time.Second)
	for !cli.IsConnected() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !cli.IsConnected() {
		t.Fatal("client failed to connect to server")
	}

	// Client -> Server Call
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := cli.Call(ctx, 0x01, []byte("ping"))
	if err != nil || string(resp) != "srv:ping" {
		t.Fatalf("unexpected call result: resp=%q err=%v", resp, err)
	}

	// Server -> Client BroadcastPush
	srv.BroadcastPush(0x02, []byte("hello-client"))
	select {
	case got := <-pushCh:
		if got != "hello-client" {
			t.Fatalf("unexpected push: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for server push")
	}

	// Built-in FlagPing -> FlagPong heartbeat
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer pingCancel()
	if err := cli.ping(pingCtx); err != nil {
		t.Fatalf("heartbeat ping failed: %v", err)
	}
}

func TestPingTimeoutReconnectsAndCallsOnConnected(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var connsMu sync.Mutex
	var conns []net.Conn
	defer func() {
		connsMu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		connsMu.Unlock()
	}()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			connsMu.Lock()
			conns = append(conns, c)
			connsMu.Unlock()
			// Reply to the initial handshake FlagPing with FlagPong, then drain
			// subsequent bytes without replying to simulate a hung/half-open peer.
			go func(conn net.Conn) {
				hdr := make([]byte, HeaderSize)
				if _, err := io.ReadFull(conn, hdr); err != nil {
					return
				}
				if hdr[2] == FlagPing {
					pong := make([]byte, HeaderSize)
					copy(pong, hdr)
					pong[2] = FlagPong
					_, _ = conn.Write(pong)
				}
				buf := make([]byte, 256)
				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}(c)
		}
	}()

	connectedCh := make(chan struct{}, 4)
	cli := NewClient(Config{
		Address:      ln.Addr().String(),
		PingInterval: 100 * time.Millisecond,
		OnConnected: func() {
			connectedCh <- struct{}{}
		},
	})
	cli.Start()
	defer cli.Close()

	select {
	case <-connectedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for initial OnConnected")
	}

	select {
	case <-connectedCh:
	case <-time.After(6 * time.Second):
		t.Fatal("timeout waiting for reconnect OnConnected after ping timeout")
	}
}

func TestV2CallMethod(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	a := NewConnClient(c1, Config{Name: "A"})
	b := NewConnClient(c2, Config{Name: "B"})
	defer a.Close()
	defer b.Close()

	b.RegisterMethodHandler("xdebug.sink.set", func(_ context.Context, method string, params json.RawMessage) (any, error) {
		var req struct {
			Enable bool `json:"enable"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, err
		}
		return map[string]any{"method": method, "enabled": req.Enable}, nil
	})
	b.RegisterMethodHandler("fail.method", func(_ context.Context, _ string, _ json.RawMessage) (any, error) {
		return nil, errors.New("boom")
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var out struct {
		Method  string `json:"method"`
		Enabled bool   `json:"enabled"`
	}
	if err := a.CallMethod(ctx, "xdebug.sink.set", map[string]bool{"enable": true}, &out); err != nil {
		t.Fatalf("CallMethod failed: %v", err)
	}
	if out.Method != "xdebug.sink.set" || !out.Enabled {
		t.Fatalf("unexpected out: %+v", out)
	}

	if err := a.CallMethod(ctx, "fail.method", nil, nil); err == nil || err.Error() != "boom" {
		t.Fatalf("expected 'boom', got %v", err)
	}

	if err := a.CallMethod(ctx, "unknown.method", nil, nil); err == nil || err.Error() != "method not found" {
		t.Fatalf("expected 'method not found', got %v", err)
	}
}

func TestImmediateEOFOnConnectDoesNotCallOnConnected(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var allowConnect atomic.Bool
	var srvClientsMu sync.Mutex
	var srvClients []*Client
	defer func() {
		srvClientsMu.Lock()
		for _, c := range srvClients {
			_ = c.Close()
		}
		srvClientsMu.Unlock()
	}()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if !allowConnect.Load() {
				_ = c.Close()
				continue
			}
			sc := NewConnClient(c, Config{Name: "srv"})
			srvClientsMu.Lock()
			srvClients = append(srvClients, sc)
			srvClientsMu.Unlock()
		}
	}()

	var onConnectedCount atomic.Int32
	var onDisconnectedCount atomic.Int32
	cli := NewClient(Config{
		Address:     ln.Addr().String(),
		DialTimeout: 200 * time.Millisecond,
		OnConnected: func() {
			onConnectedCount.Add(1)
		},
		OnDisconnected: func(error) {
			onDisconnectedCount.Add(1)
		},
	})
	cli.Start()
	defer cli.Close()

	time.Sleep(2200 * time.Millisecond)

	if got := onConnectedCount.Load(); got != 0 {
		t.Fatalf("expected OnConnected count 0 while peer closes immediately, got %d", got)
	}
	if got := onDisconnectedCount.Load(); got != 0 {
		t.Fatalf("expected OnDisconnected count 0 while peer closes immediately, got %d", got)
	}
	if cli.IsConnected() {
		t.Fatal("expected IsConnected() to be false while peer closes immediately")
	}

	allowConnect.Store(true)
	deadline := time.Now().Add(3 * time.Second)
	for !cli.IsConnected() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !cli.IsConnected() {
		t.Fatal("expected client to connect once peer becomes healthy")
	}
	time.Sleep(50 * time.Millisecond)
	if got := onConnectedCount.Load(); got != 1 {
		t.Fatalf("expected OnConnected count 1 after peer becomes healthy, got %d", got)
	}
}

func TestUnresponsivePeerOnConnectDoesNotCallOnConnected(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var connsMu sync.Mutex
	var conns []net.Conn
	defer func() {
		connsMu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		connsMu.Unlock()
	}()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			connsMu.Lock()
			conns = append(conns, c)
			connsMu.Unlock()
			go func(conn net.Conn) {
				buf := make([]byte, 256)
				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}(c)
		}
	}()

	var onConnectedCount atomic.Int32
	var onDisconnectedCount atomic.Int32
	cli := NewClient(Config{
		Address:     ln.Addr().String(),
		DialTimeout: 200 * time.Millisecond,
		OnConnected: func() {
			onConnectedCount.Add(1)
		},
		OnDisconnected: func(error) {
			onDisconnectedCount.Add(1)
		},
	})
	cli.Start()
	defer cli.Close()

	time.Sleep(1500 * time.Millisecond)

	if got := onConnectedCount.Load(); got != 0 {
		t.Fatalf("expected OnConnected count 0 for unresponsive peer, got %d", got)
	}
	if got := onDisconnectedCount.Load(); got != 0 {
		t.Fatalf("expected OnDisconnected count 0 for unresponsive peer, got %d", got)
	}
	if cli.IsConnected() {
		t.Fatal("expected IsConnected() to be false for unresponsive peer")
	}
}
