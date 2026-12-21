// Package sbx wraps the Docker Sandboxes `sbx` command-line tool.
package sbx

import (
	"context"
	"os/exec"
	"strings"
)

// Sandbox is one row of `sbx ls`.
type Sandbox struct {
	Name      string
	Agent     string
	Status    string
	Ports     []string
	Workspace string
	Created   string
}

// Running reports whether the sandbox is currently running.
func (s Sandbox) Running() bool {
	st := strings.ToLower(s.Status)
	return strings.Contains(st, "running") || st == "up" || strings.HasPrefix(st, "up ")
}

// CleanStatus returns the status without decorative glyphs such as "●".
func (s Sandbox) CleanStatus() string {
	st := strings.TrimSpace(strings.TrimLeft(s.Status, "●○◉• "))
	if st == "" {
		return "unknown"
	}
	return st
}

// CreateOptions describes a new sandbox.
type CreateOptions struct {
	Agent string
	Name  string
	Paths []string
}

// Client is everything lazysbx needs from sbx. It is an interface so the UI
// can run against a fake (demo mode, tests).
type Client interface {
	List(ctx context.Context) ([]Sandbox, error)
	Inspect(ctx context.Context, name string) (string, error)
	Ports(ctx context.Context, name string) (string, error)
	PolicyLog(ctx context.Context, name string) (string, error)
	DiskUsage(ctx context.Context) (string, error)
	Version(ctx context.Context) (string, error)

	Start(ctx context.Context, name string) error
	Stop(ctx context.Context, names ...string) error
	Remove(ctx context.Context, names ...string) error
	Create(ctx context.Context, opts CreateOptions) error
	PublishPort(ctx context.Context, name, spec string) error
	UnpublishPort(ctx context.Context, name, spec string) error

	// AttachCmd and ShellCmd return commands that take over the terminal.
	AttachCmd(name string) *exec.Cmd
	ShellCmd(name string) *exec.Cmd

	// Cloud reports whether the client targets cloud sandboxes.
	Cloud() bool
	// WithCloud returns a client targeting local (false) or cloud (true) sandboxes.
	WithCloud(cloud bool) Client
}
