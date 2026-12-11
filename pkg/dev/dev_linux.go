package dev

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// GetDeviceIDFromDiskLegacy is the previous CLI-based (df/lsblk/blkid) implementation.
// Deprecated: Use GetDeviceIDFromDisk instead.
func GetDeviceIDFromDiskLegacy() string {
	execPath, err := os.Executable()
	if err != nil {
		return ""
	}
	var args []string = []string{"-h", "--output=target", execPath}
	cmd := exec.Command("df", args...)
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	arr := strings.Split(string(output), "\n")
	if len(arr) < 2 {
		return ""
	}
	mountPoint := arr[1]

	var args1 []string = []string{"-r", "-p", "-i", "-o", "NAME,MOUNTPOINT", "--noheadings"}
	cmdLsblk := exec.Command("lsblk", args1...)
	output, err = cmdLsblk.Output()
	if err != nil {
		return ""
	}
	arr = strings.Split(string(output), "\n")
	var device string = ""
	for _, line := range arr {
		lineArr := strings.Split(line, " ")
		if len(lineArr) != 2 {
			continue
		}
		mp := lineArr[1]
		disk := lineArr[0]
		if mp == mountPoint {
			device = disk
			break
		}
	}
	if device == "" {
		return ""
	}

	var args2 []string = []string{"-s", "UUID", "-o", "value", device}
	cmdBlkid := exec.Command("blkid", args2...)
	output, err = cmdBlkid.Output()
	if err != nil {
		return ""
	}
	uuid := strings.TrimSpace(string(output))
	if !isLikelyDiskUUID(uuid) {
		return ""
	}
	return uuid
}

// GetProductUUID returns the DMI/SMBIOS product UUID (or device-tree serial on ARM),
// filtering out empty and known placeholder values.
func GetProductUUID() string {
	for _, p := range []string{
		"/sys/class/dmi/id/product_uuid",
		"/proc/device-tree/serial-number",
	} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if id := normalizeProductUUID(string(data)); id != "" {
			return id
		}
	}
	return ""
}

func GetDeviceIDFromFile() string {
	var deviceIDFiles []string = []string{
		"/etc/machine-id",
		"/var/lib/dbus/machine-id",
		"/sys/block/mmcblk0/device/serial",
	}
	for _, filep := range deviceIDFiles {
		file, err := os.Open(filep)
		if err != nil {
			continue
		}

		data, _ := io.ReadAll(file)
		deviceid := strings.Trim(string(data), " \r\n\t ")
		file.Close()
		if deviceid != "" {
			return deviceid
		}
	}
	return ""
}

// GetDeviceID returns the machine identifier in priority order:
// 1. /sys/class/dmi/id/product_uuid (with placeholder filtering)
// 2. root partition disk UUID (with LABEL filtering)
// 3. /etc/machine-id (and fallback device files)
func GetDeviceID() string {
	if id := GetProductUUID(); id != "" {
		return id
	}
	if id := GetDeviceIDFromDisk(); id != "" {
		return id
	}
	return GetDeviceIDFromFile()
}

// GetDeviceIDLegacy uses the legacy CLI-based disk lookup before falling back to file.
// Deprecated: Use GetDeviceID instead.
func GetDeviceIDLegacy() string {
	id := GetDeviceIDFromDiskLegacy()
	if id != "" {
		return id
	}

	return GetDeviceIDFromFile()
}

// weak device id, file is ok
func GetDevID() string {
	id := GetDeviceIDFromFile()
	if id != "" {
		return id
	}

	return GetDeviceIDFromDisk()
}

// GetDeviceIDFromDisk returns the filesystem UUID of the partition holding the
// current executable using pure-Go lookups (/proc/self/mountinfo, /dev/disk/by-uuid,
// and /run/udev/data).
func GetDeviceIDFromDisk() string {
	execPath, err := os.Executable()
	if err != nil {
		return ""
	}
	resolvedExec, err := filepath.EvalSymlinks(execPath)
	if err != nil {
		resolvedExec = execPath
	}

	info, err := os.Stat(resolvedExec)
	if err != nil {
		return ""
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}

	major := linuxMajor(uint64(st.Dev))
	minor := linuxMinor(uint64(st.Dev))
	devID := fmt.Sprintf("%d:%d", major, minor)

	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return ""
	}

	mountSource := normalizeMountSource(parseMountInfoForDev(string(data), devID, resolvedExec))
	if strings.HasPrefix(mountSource, "/dev/disk/by-uuid/") {
		if _, err := os.Stat(mountSource); err == nil {
			if name := filepath.Base(mountSource); isLikelyDiskUUID(name) {
				return name
			}
		}
	}

	realDev, blockRdev := resolveBlockDevice(mountSource, major, minor)
	if realDev == "" && blockRdev == 0 {
		return ""
	}

	if uuid := findUUIDByBlockDevice(realDev, blockRdev); isLikelyDiskUUID(uuid) {
		return uuid
	}
	return ""
}

func resolveBlockDevice(mountSource string, major, minor uint32) (string, uint64) {
	var realDev string
	if mountSource != "" && mountSource != "/dev/root" {
		if resolved, err := filepath.EvalSymlinks(mountSource); err == nil {
			realDev = resolved
		}
	}

	if realDev == "" && major != 0 {
		sysBlock := fmt.Sprintf("/sys/dev/block/%d:%d", major, minor)
		if sysPath, err := filepath.EvalSymlinks(sysBlock); err == nil {
			devCandidate := filepath.Join("/dev", filepath.Base(sysPath))
			if resolved, err := filepath.EvalSymlinks(devCandidate); err == nil {
				realDev = resolved
			}
		}
	}

	if realDev == "" {
		return "", 0
	}

	var blockRdev uint64
	if devInfo, err := os.Stat(realDev); err == nil {
		if devSt, ok := devInfo.Sys().(*syscall.Stat_t); ok {
			blockRdev = uint64(devSt.Rdev)
		}
	}
	return realDev, blockRdev
}

func findUUIDByBlockDevice(realDev string, blockRdev uint64) string {
	const byUUIDDir = "/dev/disk/by-uuid"
	if entries, err := os.ReadDir(byUUIDDir); err == nil {
		for _, entry := range entries {
			p := filepath.Join(byUUIDDir, entry.Name())
			if blockRdev != 0 {
				if info, err := os.Stat(p); err == nil {
					if st, ok := info.Sys().(*syscall.Stat_t); ok && uint64(st.Rdev) == blockRdev {
						return entry.Name()
					}
				}
			}
			if realDev != "" {
				if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved == realDev {
					return entry.Name()
				}
			}
		}
	}

	if blockRdev != 0 {
		udevPath := fmt.Sprintf("/run/udev/data/b%d:%d", linuxMajor(blockRdev), linuxMinor(blockRdev))
		if data, err := os.ReadFile(udevPath); err == nil {
			if uuid := parseUdevDataUUID(string(data)); uuid != "" {
				return uuid
			}
		}
	}

	return ""
}
