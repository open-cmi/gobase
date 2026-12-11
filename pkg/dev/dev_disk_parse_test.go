package dev

import (
	"os"
	"path/filepath"
	"testing"
)

func encodeLinuxDev(major, minor uint32) uint64 {
	return (uint64(minor) & 0xff) |
		((uint64(major) & 0xfff) << 8) |
		((uint64(minor) & ^uint64(0xff)) << 12) |
		((uint64(major) & ^uint64(0xfff)) << 32)
}

func TestLinuxMajorMinor(t *testing.T) {
	cases := []struct {
		major uint32
		minor uint32
	}{
		{8, 1},
		{253, 0},
		{259, 65536},
	}
	for _, tc := range cases {
		dev := encodeLinuxDev(tc.major, tc.minor)
		if got := linuxMajor(dev); got != tc.major {
			t.Fatalf("linuxMajor(%d:%d) = %d, want %d", tc.major, tc.minor, got, tc.major)
		}
		if got := linuxMinor(dev); got != tc.minor {
			t.Fatalf("linuxMinor(%d:%d) = %d, want %d", tc.major, tc.minor, got, tc.minor)
		}
	}
}

func TestUnescapeMountPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/var/lib/app", "/var/lib/app"},
		{`/mnt/my\040drive`, "/mnt/my drive"},
		{`/mnt/a\134b`, `/mnt/a\b`},
		{`/mnt/tab\011dir`, "/mnt/tab\tdir"},
	}
	for _, tc := range cases {
		if got := unescapeMountPath(tc.in); got != tc.want {
			t.Fatalf("unescapeMountPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseMountInfoForDev(t *testing.T) {
	mountinfo := `22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw
23 22 8:17 / /data rw,relatime shared:2 - ext4 /dev/sdb1 rw
24 22 8:1 /var/lib/app /opt/app rw,relatime shared:3 - ext4 /dev/sda1 rw
25 22 8:33 / /mnt/my\040drive rw,relatime shared:4 - ext4 /dev/sdc1 rw
26 22 0:35 /@ / rw,relatime shared:5 - btrfs /dev/nvme0n1p2 rw,ssd
`

	if got := parseMountInfoForDev(mountinfo, "8:1", "/usr/local/bin/app"); got != "/dev/sda1" {
		t.Fatalf("root mount = %q, want /dev/sda1", got)
	}
	if got := parseMountInfoForDev(mountinfo, "8:17", "/data/service/bin"); got != "/dev/sdb1" {
		t.Fatalf("/data mount = %q, want /dev/sdb1", got)
	}
	if got := parseMountInfoForDev(mountinfo, "8:1", "/opt/app/bin"); got != "/dev/sda1" {
		t.Fatalf("bind mount = %q, want /dev/sda1", got)
	}
	if got := parseMountInfoForDev(mountinfo, "8:33", "/mnt/my drive/bin"); got != "/dev/sdc1" {
		t.Fatalf("escaped space mount = %q, want /dev/sdc1", got)
	}
	if got := parseMountInfoForDev(mountinfo, "0:35", "/usr/bin/app"); got != "/dev/nvme0n1p2" {
		t.Fatalf("btrfs mount = %q, want /dev/nvme0n1p2", got)
	}
	if got := parseMountInfoForDev(mountinfo, "99:99", "/usr/bin/app"); got != "" {
		t.Fatalf("non-matching devID = %q, want empty", got)
	}
}

func TestParseUdevDataUUID(t *testing.T) {
	udev := `S:disk/by-uuid/1234-5678
E:ID_FS_TYPE=ext4
E:ID_FS_UUID=1234-5678-abcd
E:ID_FS_USAGE=filesystem
`
	if got := parseUdevDataUUID(udev); got != "1234-5678-abcd" {
		t.Fatalf("parseUdevDataUUID = %q, want 1234-5678-abcd", got)
	}
	if got := parseUdevDataUUID("E:ID_FS_TYPE=ext4\n"); got != "" {
		t.Fatalf("missing UUID = %q, want empty", got)
	}
}

func TestFindUUIDInByUUIDDir(t *testing.T) {
	tmpDir := t.TempDir()
	devDir := filepath.Join(tmpDir, "dev")
	byUUIDDir := filepath.Join(tmpDir, "by-uuid")
	if err := os.MkdirAll(devDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(byUUIDDir, 0o755); err != nil {
		t.Fatal(err)
	}

	realDev := filepath.Join(devDir, "sda1")
	if err := os.WriteFile(realDev, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	resolvedDev, err := filepath.EvalSymlinks(realDev)
	if err != nil {
		t.Fatal(err)
	}

	const wantUUID = "aaaa-bbbb-cccc-dddd"
	if err := os.Symlink(resolvedDev, filepath.Join(byUUIDDir, wantUUID)); err != nil {
		t.Fatal(err)
	}

	if got := findUUIDInByUUIDDir(byUUIDDir, resolvedDev); got != wantUUID {
		t.Fatalf("findUUIDInByUUIDDir = %q, want %q", got, wantUUID)
	}
	if got := findUUIDInByUUIDDir(byUUIDDir, filepath.Join(devDir, "nonexistent")); got != "" {
		t.Fatalf("non-matching dev = %q, want empty", got)
	}
}

func TestNormalizeProductUUID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"4C4C4544-004B-5810-8036-B2C04F4A3532\n", "4c4c4544-004b-5810-8036-b2c04f4a3532"},
		{"00000000-0000-0000-0000-000000000000\n", ""},
		{"FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF", ""},
		{"03000200-0400-0500-0006-000700080009", ""},
		{"To Be Filled By O.E.M.\x00", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := normalizeProductUUID(tc.in); got != tc.want {
			t.Fatalf("normalizeProductUUID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeMountSourceAndDiskUUID(t *testing.T) {
	if got := normalizeMountSource("LABEL=cloudimg-rootfs"); got != "/dev/disk/by-label/cloudimg-rootfs" {
		t.Fatalf("normalizeMountSource LABEL = %q", got)
	}
	if got := normalizeMountSource(`UUID="1234-5678"`); got != "/dev/disk/by-uuid/1234-5678" {
		t.Fatalf("normalizeMountSource UUID = %q", got)
	}
	if !isLikelyDiskUUID("1234-5678-abcd") {
		t.Fatal("expected valid disk UUID")
	}
	if isLikelyDiskUUID("LABEL=rootfs") || isLikelyDiskUUID("/dev/sda1") || isLikelyDiskUUID("") {
		t.Fatal("expected invalid disk UUID to be rejected")
	}
}
