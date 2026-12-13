package xstream

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func resetForTest() {
	Fini()
	mu.Lock()
	handlers = make(map[string]EventHandler)
	mu.Unlock()
	gConf = Config{}
}

func TestInitUnconfigured(t *testing.T) {
	resetForTest()
	defer resetForTest()

	if err := Init(); err != nil {
		t.Fatalf("Init() unexpected error: %v", err)
	}
	if Default() != nil {
		t.Fatalf("expected Default() to be nil when unconfigured")
	}
}

func TestRegisterHandlerValidationAndDuplicate(t *testing.T) {
	resetForTest()
	defer resetForTest()

	noop := func(string, json.RawMessage) {}

	if err := RegisterHandler("", noop); err == nil {
		t.Fatal("expected error for empty event name")
	}
	if err := RegisterHandler("ev1", nil); err == nil {
		t.Fatal("expected error for nil handler")
	}
	if err := RegisterHandler("ev1", noop); err != nil {
		t.Fatalf("unexpected error registering ev1: %v", err)
	}
	if err := RegisterHandler("ev1", noop); err == nil {
		t.Fatal("expected error for duplicate event registration")
	}
}

func TestInitAndReceiveEvents(t *testing.T) {
	resetForTest()
	defer resetForTest()

	tmpDir, err := os.MkdirTemp("/tmp", "es-xs-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)
	sockPath := filepath.Join(tmpDir, "s.sock")

	got1 := make(chan string, 1)
	if err := RegisterHandler("ev1", func(event string, content json.RawMessage) {
		got1 <- event + ":" + string(content)
	}); err != nil {
		t.Fatal(err)
	}

	rawCfg, _ := json.Marshal(Config{Method: "tcp", Channel: "unix://" + sockPath})
	if err := Parse(rawCfg); err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if err := Init(); err != nil {
		t.Fatalf("Init() failed: %v", err)
	}
	if Default() == nil {
		t.Fatal("expected Default() to be non-nil after Init()")
	}

	got2 := make(chan string, 1)
	if err := RegisterHandler("ev2", func(event string, content json.RawMessage) {
		got2 <- event + ":" + string(content)
	}); err != nil {
		t.Fatal(err)
	}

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

	payload := `{"event":"ev1","content":{"a":1}}` + "\n" + `{"event":"ev2","content":{"b":2}}` + "\n"
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	select {
	case v := <-got1:
		if v != `ev1:{"a":1}` {
			t.Fatalf("unexpected ev1 payload: %q", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ev1")
	}

	select {
	case v := <-got2:
		if v != `ev2:{"b":2}` {
			t.Fatalf("unexpected ev2 payload: %q", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ev2")
	}

	Fini()
	if Default() != nil {
		t.Fatal("expected Default() to be nil after Fini()")
	}
}
