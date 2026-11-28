package svcmgr

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSystemdManager(t *testing.T) {
	var calls [][]string
	mgr := newSystemdManager(func(name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		if len(args) >= 1 && args[0] == "is-active" {
			return []byte("active\n"), nil
		}
		return nil, nil
	})

	if err := mgr.Start("mota-core"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Restart("mota-core"); err != nil {
		t.Fatal(err)
	}
	ok, err := mgr.IsRunning("mota-core")
	if err != nil || !ok {
		t.Fatalf("expected running=true, got %v err=%v", ok, err)
	}

	want := [][]string{
		{"systemctl", "start", "mota-core"},
		{"systemctl", "restart", "mota-core"},
		{"systemctl", "is-active", "mota-core"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestSysvinitManager(t *testing.T) {
	var calls [][]string
	mgr := newSysvinitManager(func(name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return []byte("running"), nil
	})

	if err := mgr.Start("mota-core"); err != nil {
		t.Fatal(err)
	}
	ok, err := mgr.IsRunning("mota-core")
	if err != nil || !ok {
		t.Fatalf("expected running=true, got %v err=%v", ok, err)
	}
	if err := mgr.Stop("mota-core"); err != nil {
		t.Fatal(err)
	}

	want := [][]string{
		{"service", "mota-core", "start"},
		{"service", "mota-core", "status"},
		{"service", "mota-core", "stop"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestProcessManager(t *testing.T) {
	dir := t.TempDir()
	pm := NewProcessManager(ProcessSpec{
		Name:        "sleeper",
		Command:     "sleep",
		Args:        []string{"30"},
		PidFile:     filepath.Join(dir, "sleeper.pid"),
		LogFile:     filepath.Join(dir, "sleeper.log"),
		StopTimeout: time.Second,
	})

	if err := pm.Start("sleeper"); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	ok, err := pm.IsRunning("sleeper")
	if err != nil || !ok {
		t.Fatalf("expected running=true, got %v err=%v", ok, err)
	}

	if err := pm.Stop("sleeper"); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	ok, err = pm.IsRunning("sleeper")
	if err != nil || ok {
		t.Fatalf("expected running=false after Stop, got %v err=%v", ok, err)
	}
}
