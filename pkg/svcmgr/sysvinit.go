package svcmgr

import (
	"fmt"
	"os/exec"
	"strings"
)

type sysvinitManager struct {
	run cmdRunner
}

func newSysvinitManager(run cmdRunner) *sysvinitManager {
	return &sysvinitManager{run: run}
}

func (m *sysvinitManager) serviceCmd(name, action string) error {
	out, err := m.run("service", name, action)
	if err != nil {
		return fmt.Errorf("service %s %s: %w (%s)", name, action, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *sysvinitManager) Start(name string) error   { return m.serviceCmd(name, "start") }
func (m *sysvinitManager) Stop(name string) error    { return m.serviceCmd(name, "stop") }
func (m *sysvinitManager) Restart(name string) error { return m.serviceCmd(name, "restart") }
func (m *sysvinitManager) Reload(name string) error  { return m.serviceCmd(name, "reload") }

func (m *sysvinitManager) Enable(name string) error {
	if _, err := exec.LookPath("update-rc.d"); err == nil {
		out, err := m.run("update-rc.d", name, "defaults")
		if err != nil {
			return fmt.Errorf("update-rc.d %s defaults: %w (%s)", name, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	out, err := m.run("chkconfig", name, "on")
	if err != nil {
		return fmt.Errorf("chkconfig %s on: %w (%s)", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *sysvinitManager) Disable(name string) error {
	if _, err := exec.LookPath("update-rc.d"); err == nil {
		out, err := m.run("update-rc.d", name, "remove")
		if err != nil {
			return fmt.Errorf("update-rc.d %s remove: %w (%s)", name, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	out, err := m.run("chkconfig", name, "off")
	if err != nil {
		return fmt.Errorf("chkconfig %s off: %w (%s)", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *sysvinitManager) IsRunning(name string) (bool, error) {
	_, err := m.run("service", name, "status")
	if err != nil {
		return false, nil
	}
	return true, nil
}
