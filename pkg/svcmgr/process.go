package svcmgr

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ProcessSpec describes how to launch and manage a standalone background process.
type ProcessSpec struct {
	Name        string
	Command     string
	Args        []string
	WorkDir     string
	Env         []string
	PidFile     string        // default: /var/run/<name>.pid
	LogFile     string        // optional stdout/stderr file path
	StopTimeout time.Duration // default: 5s
}

// ProcessManager manages standalone processes without systemd/init.
type ProcessManager struct {
	mu    sync.RWMutex
	specs map[string]ProcessSpec
}

// NewProcessManager creates a ProcessManager.
func NewProcessManager(specs ...ProcessSpec) *ProcessManager {
	pm := &ProcessManager{
		specs: make(map[string]ProcessSpec),
	}
	for _, s := range specs {
		pm.Register(s)
	}
	return pm
}

// Register adds or updates a ProcessSpec.
func (pm *ProcessManager) Register(spec ProcessSpec) {
	if spec.PidFile == "" {
		spec.PidFile = filepath.Join("/var/run", spec.Name+".pid")
	}
	if spec.StopTimeout <= 0 {
		spec.StopTimeout = 5 * time.Second
	}
	pm.mu.Lock()
	pm.specs[spec.Name] = spec
	pm.mu.Unlock()
}

func (pm *ProcessManager) getSpec(name string) (ProcessSpec, error) {
	pm.mu.RLock()
	spec, ok := pm.specs[name]
	pm.mu.RUnlock()
	if !ok {
		return ProcessSpec{}, fmt.Errorf("svcmgr/process: %q not registered", name)
	}
	return spec, nil
}

func (pm *ProcessManager) Start(name string) error {
	spec, err := pm.getSpec(name)
	if err != nil {
		return err
	}
	if running, _ := pm.IsRunning(name); running {
		return nil
	}

	cmd := exec.Command(spec.Command, spec.Args...)
	if spec.WorkDir != "" {
		cmd.Dir = spec.WorkDir
	}
	if len(spec.Env) > 0 {
		cmd.Env = append(os.Environ(), spec.Env...)
	}

	var logf *os.File
	if spec.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(spec.LogFile), 0755); err != nil {
			return err
		}
		logf, err = os.OpenFile(spec.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return err
		}
		cmd.Stdout = logf
		cmd.Stderr = logf
	}

	if err := cmd.Start(); err != nil {
		if logf != nil {
			_ = logf.Close()
		}
		return err
	}

	if err := os.MkdirAll(filepath.Dir(spec.PidFile), 0755); err == nil {
		_ = os.WriteFile(spec.PidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0644)
	}

	// Reap child in background so it doesn't become a zombie.
	go func() {
		_ = cmd.Wait()
		if logf != nil {
			_ = logf.Close()
		}
	}()
	return nil
}

func (pm *ProcessManager) Stop(name string) error {
	spec, err := pm.getSpec(name)
	if err != nil {
		return err
	}

	pid, err := readPidFile(spec.PidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		_ = os.Remove(spec.PidFile)
		return nil
	}

	if err := proc.Signal(syscall.SIGTERM); err != nil {
		_ = os.Remove(spec.PidFile)
		return nil
	}

	deadline := time.Now().Add(spec.StopTimeout)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			_ = os.Remove(spec.PidFile)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	_ = proc.Signal(syscall.SIGKILL)
	_ = os.Remove(spec.PidFile)
	return nil
}

func (pm *ProcessManager) Restart(name string) error {
	if err := pm.Stop(name); err != nil {
		return err
	}
	return pm.Start(name)
}

func (pm *ProcessManager) Enable(name string) error  { return nil }
func (pm *ProcessManager) Disable(name string) error { return nil }

func (pm *ProcessManager) IsRunning(name string) (bool, error) {
	spec, err := pm.getSpec(name)
	if err != nil {
		return false, err
	}
	pid, err := readPidFile(spec.PidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return pidAlive(pid), nil
}

func readPidFile(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func (pm *ProcessManager) Reload(name string) error {
	spec, err := pm.getSpec(name)
	if err != nil {
		return err
	}
	pid, err := readPidFile(spec.PidFile)
	if err != nil {
		return fmt.Errorf("svcmgr/process: %q is not running (%w)", name, err)
	}
	return syscall.Kill(pid, syscall.SIGHUP)
}
