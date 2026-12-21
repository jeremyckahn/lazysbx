package sbx

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// CLI is a Client backed by the real `sbx` binary.
type CLI struct {
	Bin   string // path to sbx; defaults to "sbx"
	Shell string // shell used by ShellCmd; defaults to "bash"
	cloud bool

	// run executes a command and returns its combined stdout; overridable in tests.
	run func(ctx context.Context, bin string, args ...string) (string, error)
}

// NewCLI returns a CLI client.
func NewCLI(bin, shell string, cloud bool) *CLI {
	if bin == "" {
		bin = "sbx"
	}
	if shell == "" {
		shell = "bash"
	}
	return &CLI{Bin: bin, Shell: shell, cloud: cloud, run: runCommand}
}

func runCommand(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("%s %s: %s", bin, strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func (c *CLI) args(args ...string) []string {
	if c.cloud {
		return append([]string{"--cloud"}, args...)
	}
	return args
}

func (c *CLI) exec(ctx context.Context, args ...string) (string, error) {
	return c.run(ctx, c.Bin, c.args(args...)...)
}

func (c *CLI) Cloud() bool { return c.cloud }

func (c *CLI) WithCloud(cloud bool) Client {
	cp := *c
	cp.cloud = cloud
	return &cp
}

func (c *CLI) List(ctx context.Context) ([]Sandbox, error) {
	out, err := c.exec(ctx, "ls", "--format", "json")
	if err == nil {
		if sbs, perr := ParseListJSON([]byte(out)); perr == nil {
			return sbs, nil
		}
	}
	// Fall back to the human-readable table.
	tbl, terr := c.exec(ctx, "ls")
	if terr != nil {
		if err != nil {
			return nil, err
		}
		return nil, terr
	}
	return ParseListTable(tbl), nil
}

func (c *CLI) Inspect(ctx context.Context, name string) (string, error) {
	return c.exec(ctx, "inspect", name)
}

func (c *CLI) Ports(ctx context.Context, name string) (string, error) {
	return c.exec(ctx, "port", "ls", name)
}

func (c *CLI) PolicyLog(ctx context.Context, name string) (string, error) {
	return c.exec(ctx, "policy", "log", name)
}

func (c *CLI) DiskUsage(ctx context.Context) (string, error) {
	return c.exec(ctx, "df")
}

func (c *CLI) Version(ctx context.Context) (string, error) {
	return c.run(ctx, c.Bin, "version")
}

func (c *CLI) Start(ctx context.Context, name string) error {
	_, err := c.exec(ctx, "run", "--detach", "--name", name)
	return err
}

func (c *CLI) Stop(ctx context.Context, names ...string) error {
	_, err := c.exec(ctx, append([]string{"stop"}, names...)...)
	return err
}

// Remove force-removes sandboxes. lazysbx asks for confirmation itself.
func (c *CLI) Remove(ctx context.Context, names ...string) error {
	_, err := c.exec(ctx, append([]string{"rm", "--force"}, names...)...)
	return err
}

func (c *CLI) Create(ctx context.Context, o CreateOptions) error {
	args := []string{"create"}
	if o.Name != "" {
		args = append(args, "--name", o.Name)
	}
	args = append(args, o.Agent)
	args = append(args, o.Paths...)
	_, err := c.exec(ctx, args...)
	return err
}

func (c *CLI) PublishPort(ctx context.Context, name, spec string) error {
	_, err := c.exec(ctx, "port", "publish", name, spec)
	return err
}

func (c *CLI) UnpublishPort(ctx context.Context, name, spec string) error {
	_, err := c.exec(ctx, "port", "unpublish", name, spec)
	return err
}

func (c *CLI) AttachCmd(name string) *exec.Cmd {
	if c.cloud {
		return exec.Command(c.Bin, c.args("attach", name)...)
	}
	return exec.Command(c.Bin, "run", "--name", name)
}

func (c *CLI) ShellCmd(name string) *exec.Cmd {
	return exec.Command(c.Bin, c.args("exec", "-it", name, c.Shell)...)
}
