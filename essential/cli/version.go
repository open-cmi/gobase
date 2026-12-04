package cli

import (
	"fmt"
	"runtime/debug"
)

// Version is the application version, typically injected at build time via -ldflags.
var Version string

func SetVersion(version string) {
	Version = version
}

// GetVersion returns the injected Version, or falls back to VCS/build info, or "dev".
func GetVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		var rev, dirty string
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				if s.Value == "true" {
					dirty = "-dirty"
				}
			}
		}
		if rev != "" {
			if len(rev) > 7 {
				rev = rev[:7]
			}
			return rev + dirty
		}
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
	}
	return "dev"
}

type VersionCommand struct{}

func (c *VersionCommand) Synopsis() string {
	return "print version"
}

func (c *VersionCommand) Run() error {
	fmt.Printf("version: %s\n", GetVersion())
	return nil
}

func init() {
	Register("version", &VersionCommand{})
}
