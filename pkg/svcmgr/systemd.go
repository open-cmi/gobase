package svcmgr

import (
	"fmt"
	"strings"
)

type systemdManager struct {
	run cmdRunner
}

func newSystemdManager(run cmdRunner) *systemdManager {
	return &systemdManager{run: run}
}

func (m *systemdManager) exec(action, name string) error {
	out, err := m.run("systemctl", action, name)
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %w (%s)", action, name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *systemdManager) Start(name string) error   { return m.exec("start", name) }
func (m *systemdManager) Stop(name string) error    { return m.exec("stop", name) }
func (m *systemdManager) Restart(name string) error { return m.exec("restart", name) }
func (m *systemdManager) Reload(name string) error  { return m.exec("reload", name) }
func (m *systemdManager) Enable(name string) error  { return m.exec("enable", name) }
func (m *systemdManager) Disable(name string) error { return m.exec("disable", name) }

func (m *systemdManager) IsRunning(name string) (bool, error) {
	out, err := m.run("systemctl", "is-active", name)
	state := strings.TrimSpace(string(out))
	if err != nil {
		if state == "inactive" || state == "failed" || state == "deactivating" {
			return false, nil
		}
		return false, fmt.Errorf("systemctl is-active %s: %w (%s)", name, err, state)
	}
	return state == "active", nil
}
