package svcmgr

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// Manager defines a unified service lifecycle interface across systemd, sysvinit, and process backends.
type Manager interface {
	Start(name string) error
	Stop(name string) error
	Restart(name string) error
	Reload(name string) error
	Enable(name string) error
	Disable(name string) error
	IsRunning(name string) (bool, error)
}

type cmdRunner func(name string, args ...string) ([]byte, error)

func defaultCmdRunner(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// New creates a Manager for the specified driver: "systemd", "init" (or "sysvinit"), "process", or "auto".
func New(driver string) (Manager, error) {
	switch driver {
	case "", "auto":
		return New(AutoDetect())
	case "systemd":
		return newSystemdManager(defaultCmdRunner), nil
	case "init", "sysvinit":
		return newSysvinitManager(defaultCmdRunner), nil
	case "process":
		return NewProcessManager(), nil
	default:
		return nil, fmt.Errorf("svcmgr: unknown driver %q", driver)
	}
}

// AutoDetect detects the available service manager on the current host.
func AutoDetect() string {
	if fi, err := os.Stat("/run/systemd/system"); err == nil && fi.IsDir() {
		return "systemd"
	}
	if fi, err := os.Stat("/etc/init.d"); err == nil && fi.IsDir() {
		return "init"
	}
	return "process"
}
