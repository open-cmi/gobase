package dev

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func linuxMajor(dev uint64) uint32 {
	return uint32((dev&0x00000000000fff00)>>8) | uint32((dev&0xfffff00000000000)>>32)
}

func linuxMinor(dev uint64) uint32 {
	return uint32((dev&0x00000000000000ff)>>0) | uint32((dev&0x00000ffffff00000)>>12)
}

func unescapeMountPath(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) &&
			s[i+1] >= '0' && s[i+1] <= '7' &&
			s[i+2] >= '0' && s[i+2] <= '7' &&
			s[i+3] >= '0' && s[i+3] <= '7' {
			v, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
			if err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isPathUnderMount(targetPath, mountPoint string) bool {
	if mountPoint == "/" {
		return strings.HasPrefix(targetPath, "/")
	}
	return targetPath == mountPoint || strings.HasPrefix(targetPath, mountPoint+"/")
}

func parseMountInfoForDev(content string, devID string, targetPath string) string {
	var bestMatch string
	bestLen := -1
	var fallback string

	for _, line := range strings.Split(content, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		if fields[2] != devID {
			continue
		}
		sepIdx := -1
		for i := 6; i < len(fields); i++ {
			if fields[i] == "-" {
				sepIdx = i
				break
			}
		}
		if sepIdx == -1 || sepIdx+2 >= len(fields) {
			continue
		}

		mountPoint := unescapeMountPath(fields[4])
		mountSource := unescapeMountPath(fields[sepIdx+2])
		if fallback == "" {
			fallback = mountSource
		}

		if targetPath != "" && isPathUnderMount(targetPath, mountPoint) {
			if len(mountPoint) > bestLen {
				bestLen = len(mountPoint)
				bestMatch = mountSource
			}
		}
	}

	if bestMatch != "" {
		return bestMatch
	}
	return fallback
}

func parseUdevDataUUID(content string) string {
	const prefix = "E:ID_FS_UUID="
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func findUUIDInByUUIDDir(byUUIDDir string, realDev string) string {
	entries, err := os.ReadDir(byUUIDDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		p := filepath.Join(byUUIDDir, entry.Name())
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		if resolved == realDev {
			return entry.Name()
		}
	}
	return ""
}

func normalizeProductUUID(raw string) string {
	id := strings.ToLower(strings.TrimSpace(strings.Trim(raw, "\x00")))
	switch id {
	case "",
		"none",
		"n/a",
		"not specified",
		"to be filled by o.e.m.",
		"00000000-0000-0000-0000-000000000000",
		"ffffffff-ffff-ffff-ffff-ffffffffffff",
		"03000200-0400-0500-0006-000700080009":
		return ""
	}
	return id
}

func normalizeMountSource(mountSource string) string {
	s := strings.TrimSpace(mountSource)
	switch {
	case strings.HasPrefix(s, "LABEL="):
		label := strings.Trim(strings.TrimPrefix(s, "LABEL="), `"'`)
		if label != "" {
			return "/dev/disk/by-label/" + label
		}
	case strings.HasPrefix(s, "UUID="):
		uuid := strings.Trim(strings.TrimPrefix(s, "UUID="), `"'`)
		if uuid != "" {
			return "/dev/disk/by-uuid/" + uuid
		}
	}
	return s
}

func isLikelyDiskUUID(s string) bool {
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "LABEL=") || strings.HasPrefix(s, "UUID=") || strings.ContainsAny(s, "/ \t\r\n") {
		return false
	}
	return true
}
