package cli

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"time"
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

// ReleaseDate is the build release date (YYYY-MM-DD), typically injected at build time via -ldflags.
var ReleaseDate string

func SetReleaseDate(date string) {
	ReleaseDate = date
}

// GetReleaseDate returns the injected ReleaseDate, or falls back to VCS commit date (YYYY-MM-DD), or "".
func GetReleaseDate() string {
	if ReleaseDate != "" {
		return ReleaseDate
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.time" && len(s.Value) >= 10 {
				if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
					return t.UTC().Format("2006-01-02")
				}
				return s.Value[:10]
			}
		}
	}
	return ""
}

// BuildTime is the build timestamp, typically injected at build time via -ldflags.
var BuildTime string

func SetBuildTime(t string) {
	BuildTime = t
}

func GetBuildTime() string {
	return BuildTime
}

type VersionCommand struct{}

func (c *VersionCommand) Synopsis() string {
	return "print version"
}

func (c *VersionCommand) Run() error {
	var verbose bool
	if len(os.Args) > 2 && os.Args[1] == "version" {
		fs := flag.NewFlagSet("version", flag.ContinueOnError)
		fs.BoolVar(&verbose, "v", false, "verbose")
		fs.BoolVar(&verbose, "verbose", false, "verbose")
		if err := fs.Parse(os.Args[2:]); err != nil {
			return err
		}
	}

	fmt.Printf("version: %s\n", GetVersion())
	if verbose {
		if d := GetReleaseDate(); d != "" {
			fmt.Printf("release_date: %s\n", d)
		}
		if bt := GetBuildTime(); bt != "" {
			fmt.Printf("build_time: %s\n", bt)
		}
		if info, ok := debug.ReadBuildInfo(); ok {
			if info.GoVersion != "" {
				fmt.Printf("go_version: %s\n", info.GoVersion)
			}
			var rev, dirty, vcsTime string
			for _, s := range info.Settings {
				switch s.Key {
				case "vcs.revision":
					rev = s.Value
				case "vcs.modified":
					if s.Value == "true" {
						dirty = "-dirty"
					}
				case "vcs.time":
					vcsTime = s.Value
				}
			}
			if rev != "" {
				fmt.Printf("commit: %s\n", rev+dirty)
			}
			if vcsTime != "" {
				fmt.Printf("commit_time: %s\n", vcsTime)
			}
		}
	}
	return nil
}

func init() {
	Register("version", &VersionCommand{})
}
