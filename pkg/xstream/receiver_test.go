package xstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReceiverTCPUnixStream(t *testing.T) {
	tmpDir, err := os.MkdirTemp("/tmp", "xs-tcp-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)
	sockPath := filepath.Join(tmpDir, "s.sock")
	r := NewReceiver("tcp", "unix://"+sockPath)

	gotCh := make(chan string, 2)
	r.RegisterHandler("ufunc", func(event string, content json.RawMessage) {
		gotCh <- event + ":" + string(content)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = r.Start(ctx)
	}()

	// Wait for socket to be ready
	var conn net.Conn
	for i := 0; i < 30; i++ {
		conn, err = net.Dial("unix", sockPath)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("dial unix stream failed: %v", err)
	}
	defer conn.Close()

	// Send two back-to-back newline-delimited JSON messages in one write (tests framing)
	payload := `{"event":"ufunc","content":{"id":1}}` + "\n" + `{"event":"ufunc","content":{"id":2}}` + "\n"
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	for i := 1; i <= 2; i++ {
		select {
		case got := <-gotCh:
			want := fmt.Sprintf(`ufunc:{"id":%d}`, i)
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for message %d", i)
		}
	}
}

func TestReceiverUDPUnixgram(t *testing.T) {
	tmpDir, err := os.MkdirTemp("/tmp", "xs-udp-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)
	sockPath := filepath.Join(tmpDir, "s.sock")
	r := NewReceiver("udp", "unix://"+sockPath)

	gotCh := make(chan string, 1)
	r.RegisterHandler("alert", func(event string, content json.RawMessage) {
		gotCh <- event + ":" + string(content)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = r.Start(ctx)
	}()

	var conn net.Conn
	for i := 0; i < 30; i++ {
		conn, err = net.Dial("unixgram", sockPath)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("dial unixgram failed: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte(`{"event":"alert","content":{"level":"high"}}`)); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	select {
	case got := <-gotCh:
		if got != `alert:{"level":"high"}` {
			t.Fatalf("unexpected message: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for unixgram message")
	}
}

func TestReceiverFileTail(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "events.log")
	if err := os.WriteFile(logPath, []byte(`{"event":"ufunc","content":{"old":true}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	r := NewReceiver("file", "file://"+logPath)
	gotCh := make(chan string, 1)
	r.RegisterHandler("ufunc", func(event string, content json.RawMessage) {
		gotCh <- string(content)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = r.Start(ctx)
	}()

	time.Sleep(200 * time.Millisecond)

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"event":"ufunc","content":{"new":true}}` + "\n")
	_ = f.Close()

	select {
	case got := <-gotCh:
		if got != `{"new":true}` {
			t.Fatalf("unexpected tailed content: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for tailed file event")
	}
}
