package cli

import (
	"flag"
	"os"
	"testing"
)

type mockRunCmd struct {
	gotConfig string
}

func (m *mockRunCmd) Synopsis() string { return "mock run" }

func (m *mockRunCmd) Run() error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.StringVar(&m.gotConfig, "config", "", "config file")
	fs.StringVar(&m.gotConfig, "c", "", "config file")
	return fs.Parse(os.Args[2:])
}

func TestDefaultCommandArgs(t *testing.T) {
	origArgs := os.Args
	origMapping := cmdmapping
	origDefault := defaultCommand
	defer func() {
		os.Args = origArgs
		cmdmapping = origMapping
		defaultCommand = origDefault
	}()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"explicit subcommand", []string{"app", "run", "-c", "a.json"}, "a.json"},
		{"default with -c flag", []string{"app", "-c", "b.json"}, "b.json"},
		{"default with no args", []string{"app"}, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmdmapping = make(map[string]Command)
			m := &mockRunCmd{}
			_ = Register("run", m)
			SetDefault(m)

			os.Args = tc.args
			if err := Run(); err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			if m.gotConfig != tc.want {
				t.Fatalf("gotConfig = %q, want %q", m.gotConfig, tc.want)
			}
		})
	}
}
