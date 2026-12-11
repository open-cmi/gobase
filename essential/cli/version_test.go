package cli

import (
	"os"
	"testing"
	"time"
)

func TestVersionCommandRegistered(t *testing.T) {
	if _, ok := cmdmapping["version"]; !ok {
		t.Fatal("expected 'version' command to be registered by init()")
	}
}

func TestGetVersion(t *testing.T) {
	orig := Version
	defer func() {
		Version = orig
	}()

	Version = "v1.2.3"
	if got := GetVersion(); got != "v1.2.3" {
		t.Fatalf("GetVersion() = %q, want %q", got, "v1.2.3")
	}

	Version = ""
	if got := GetVersion(); got == "" {
		t.Fatal("GetVersion() returned empty string when Version is unset")
	}
}

func TestGetReleaseDate(t *testing.T) {
	orig := ReleaseDate
	defer func() {
		ReleaseDate = orig
	}()

	SetReleaseDate("2026-12-01")
	if got := GetReleaseDate(); got != "2026-12-01" {
		t.Fatalf("GetReleaseDate() = %q, want %q", got, "2026-12-01")
	}

	ReleaseDate = ""
	got := GetReleaseDate()
	if got != "" {
		if _, err := time.Parse("2006-01-02", got); err != nil {
			t.Fatalf("GetReleaseDate() = %q, want empty or YYYY-MM-DD: %v", got, err)
		}
	}
}

func TestGetBuildTime(t *testing.T) {
	orig := BuildTime
	defer func() {
		BuildTime = orig
	}()

	SetBuildTime("2026-12-11T12:00:00+0800")
	if got := GetBuildTime(); got != "2026-12-11T12:00:00+0800" {
		t.Fatalf("GetBuildTime() = %q, want %q", got, "2026-12-11T12:00:00+0800")
	}
}

func TestVersionCommandRun(t *testing.T) {
	origArgs := os.Args
	origVer, origDate, origBuild := Version, ReleaseDate, BuildTime
	defer func() {
		os.Args = origArgs
		Version = origVer
		ReleaseDate = origDate
		BuildTime = origBuild
	}()

	SetVersion("v1.2.3")
	SetReleaseDate("2026-12-01")
	SetBuildTime("2026-12-11T12:00:00+0800")

	os.Args = []string{"app", "version"}
	if err := (&VersionCommand{}).Run(); err != nil {
		t.Fatalf("VersionCommand.Run() default returned error: %v", err)
	}

	os.Args = []string{"app", "version", "-v"}
	if err := (&VersionCommand{}).Run(); err != nil {
		t.Fatalf("VersionCommand.Run() verbose returned error: %v", err)
	}
}
