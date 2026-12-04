package svcmgr

import (
	"errors"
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
	opMu  sync.Mutex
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
	pm.opMu.Lock()
	defer pm.opMu.Unlock()
	return pm.startLocked(name)
}

func (pm *ProcessManager) startLocked(name string) error {
	spec, err := pm.getSpec(name)
	if err != nil {
		return err
	}
	if running, _ := pm.IsRunning(name); running {
		return nil
	}

	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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

	pid := cmd.Process.Pid
	if err := os.MkdirAll(filepath.Dir(spec.PidFile), 0755); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = cmd.Wait()
		if logf != nil {
			_ = logf.Close()
		}
		return err
	}
	if err := os.WriteFile(spec.PidFile, []byte(strconv.Itoa(pid)), 0644); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = cmd.Wait()
		if logf != nil {
			_ = logf.Close()
		}
		return err
	}

	// Reap child in background so it doesn't become a zombie.
	go func() {
		_ = cmd.Wait()
		if logf != nil {
			_ = logf.Close()
		}
		if curPid, err := readPidFile(spec.PidFile); err == nil && curPid == pid {
			_ = os.Remove(spec.PidFile)
		}
	}()
	return nil
}

func (pm *ProcessManager) Stop(name string) error {
	pm.opMu.Lock()
	defer pm.opMu.Unlock()
	return pm.stopLocked(name)
}

func (pm *ProcessManager) stopLocked(name string) error {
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

	if err := signalProcessGroup(pid, syscall.SIGTERM); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			_ = os.Remove(spec.PidFile)
			return nil
		}
		return err
	}

	deadline := time.Now().Add(spec.StopTimeout)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			_ = os.Remove(spec.PidFile)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	_ = signalProcessGroup(pid, syscall.SIGKILL)
	killDeadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(killDeadline) {
		if !pidAlive(pid) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = os.Remove(spec.PidFile)
	return nil
}

func signalProcessGroup(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(-pid, sig); err == nil || !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return syscall.Kill(pid, sig)
}

func (pm *ProcessManager) Restart(name string) error {
	pm.opMu.Lock()
	defer pm.opMu.Unlock()
	if err := pm.stopLocked(name); err != nil {
		return err
	}
	return pm.startLocked(name)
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
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, err
	}
	if pid <= 0 {
		return 0, fmt.Errorf("invalid pid %d in %s", pid, path)
	}
	return pid, nil
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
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
