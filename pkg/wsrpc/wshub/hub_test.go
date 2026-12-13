package wshub

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/open-cmi/gobase/pkg/wsrpc"
	"github.com/open-cmi/gobase/pkg/wsrpc/wsnode"
)

func TestHubAndNodeEndToEndWS(t *testing.T) {
	hub := NewHub()

	onlineCh := make(chan string, 1)
	hub.RegisterOnOnline(func(nodeID, payload string) {
		onlineCh <- nodeID + ":" + payload
	})

	eventCh := make(chan string, 1)
	hub.RegisterOnEvent("alert", func(nodeID, payload string) {
		eventCh <- nodeID + ":" + payload
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.HandleWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?node_id=node-001"

	node := wsnode.NewNode(wsnode.Options{
		NodeID: "node-001",
		EndpointFunc: func() (string, error) {
			return wsURL, nil
		},
		OnConnected: func(n *wsnode.Node) {
			_ = n.SendOnline("push")
			_ = n.SendEvent("alert", "cpu_high")
		},
	})
	node.RegisterAction("echo", func(payload string) (string, error) {
		return "echo:" + payload, nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = node.Start(ctx)
	}()

	select {
	case got := <-onlineCh:
		if got != "node-001:push" {
			t.Fatalf("unexpected online notice: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for online notice")
	}

	select {
	case got := <-eventCh:
		if got != "node-001:cpu_high" {
			t.Fatalf("unexpected event: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for event")
	}

	callCtx, callCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer callCancel()
	res, err := hub.Call(callCtx, "node-001", "echo", "hello")
	if err != nil {
		t.Fatalf("hub.Call failed: %v", err)
	}
	if res != "echo:hello" {
		t.Fatalf("unexpected call result: %q", res)
	}
}

func TestSelfSignedWSS(t *testing.T) {
	hub := NewHub()

	tlsCfg, err := hub.buildTLSConfig("", "")
	if err != nil {
		t.Fatalf("buildTLSConfig failed: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.HandleWS)
	srv := httptest.NewUnstartedServer(mux)
	srv.TLS = tlsCfg
	srv.StartTLS()
	defer srv.Close()

	wssURL := "wss" + strings.TrimPrefix(srv.URL, "https") + "/ws?mcode=wss-node-001"
	dialer := websocket.Dialer{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	clientConn, _, err := dialer.Dial(wssURL, nil)
	if err != nil {
		t.Fatalf("wss dial failed: %v", err)
	}
	defer clientConn.Close()

	go func() {
		for {
			var pkt wsrpc.Packet
			if err := clientConn.ReadJSON(&pkt); err != nil {
				return
			}
			if pkt.Type == "cmd" {
				_ = clientConn.WriteJSON(wsrpc.Packet{
					RequestID: pkt.RequestID,
					Type:      "resp",
					Action:    pkt.Action,
					Payload:   "encrypted:" + pkt.Payload,
				})
			}
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := hub.Get("wss-node-001"); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := hub.Call(ctx, "wss-node-001", "ping_test", "ok")
	if err != nil {
		t.Fatalf("hub.Call over wss failed: %v", err)
	}
	if res != "encrypted:ok" {
		t.Fatalf("unexpected result: %q", res)
	}
}

type testLogger struct {
	mu   sync.Mutex
	logs []string
}

func (l *testLogger) record(level, format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logs = append(l.logs, level+": "+fmt.Sprintf(format, args...))
}

func (l *testLogger) Infof(format string, args ...any)  { l.record("INFO", format, args...) }
func (l *testLogger) Warnf(format string, args ...any)  { l.record("WARN", format, args...) }
func (l *testLogger) Errorf(format string, args ...any) { l.record("ERROR", format, args...) }

func (l *testLogger) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.logs)
}

func TestCustomLoggerInjection(t *testing.T) {
	hubLogger := &testLogger{}
	hub := NewHub(WithLogger(hubLogger))

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.HandleWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?node_id=node-log"
	nodeLogger := &testLogger{}
	connected := make(chan struct{}, 1)
	node := wsnode.NewNode(wsnode.Options{
		NodeID: "node-log",
		EndpointFunc: func() (string, error) {
			return wsURL, nil
		},
		Logger: nodeLogger,
		OnConnected: func(n *wsnode.Node) {
			select {
			case connected <- struct{}{}:
			default:
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = node.Start(ctx)
	}()

	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for node connection")
	}

	if hubLogger.count() == 0 {
		t.Fatal("expected hubLogger to receive logs")
	}
	if nodeLogger.count() == 0 {
		t.Fatal("expected nodeLogger to receive logs")
	}
}
