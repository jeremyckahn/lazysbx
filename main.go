// Command lazysbx is a terminal UI for managing Docker Sandboxes (sbx).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jeremyckahn/lazysbx/internal/sbx"
	"github.com/jeremyckahn/lazysbx/internal/ui"
)

var version = "dev"

func main() {
	var (
		bin         = flag.String("sbx", envOr("LAZYSBX_SBX", "sbx"), "path to the sbx binary (env LAZYSBX_SBX)")
		shell       = flag.String("shell", envOr("LAZYSBX_SHELL", "bash"), "shell to open with `x` (env LAZYSBX_SHELL)")
		cloud       = flag.Bool("cloud", false, "start in cloud mode (sbx --cloud)")
		demo        = flag.Bool("demo", os.Getenv("LAZYSBX_DEMO") != "", "run against fake sandboxes, without sbx (env LAZYSBX_DEMO)")
		interval    = flag.Duration("refresh", 3*time.Second, "auto-refresh interval")
		showVersion = flag.Bool("version", false, "print version and exit")
		noMouse     = flag.Bool("no-mouse", false, "disable mouse support")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "lazysbx — a terminal UI for Docker Sandboxes (sbx)\n\nUsage: lazysbx [flags]\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("lazysbx", version)
		return
	}

	var client sbx.Client
	if *demo {
		client = sbx.NewDemo()
	} else {
		if _, err := exec.LookPath(*bin); err != nil {
			fmt.Fprintf(os.Stderr, "lazysbx: could not find %q in PATH.\n"+
				"Install Docker Sandboxes (https://docs.docker.com/sandboxes-cli/), pass --sbx /path/to/sbx,\n"+
				"or try the UI with --demo.\n", *bin)
			os.Exit(1)
		}
		client = sbx.NewCLI(*bin, *shell, *cloud)
	}

	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if !*noMouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	m := ui.New(client, ui.Options{RefreshInterval: *interval, Demo: *demo})
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "lazysbx:", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
