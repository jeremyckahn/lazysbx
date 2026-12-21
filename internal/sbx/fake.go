package sbx

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fake is an in-memory Client used by demo mode and tests.
type Fake struct {
	mu        sync.Mutex
	sandboxes map[string]*Sandbox
	cloud     bool
	Delay     time.Duration
	Calls     []string
}

// NewDemo returns a Fake pre-populated with sample sandboxes.
func NewDemo() *Fake {
	f := &Fake{sandboxes: map[string]*Sandbox{}, Delay: 250 * time.Millisecond}
	for _, sb := range []Sandbox{
		{Name: "api-server", Agent: "claude", Status: "running", Ports: []string{"127.0.0.1:8080->3000/tcp4"}, Workspace: "/home/dev/api-server", Created: "2h"},
		{Name: "frontend", Agent: "codex", Status: "running", Ports: []string{"127.0.0.1:5173->5173/tcp4", "127.0.0.1:6006->6006/tcp4"}, Workspace: "/home/dev/frontend", Created: "45m"},
		{Name: "docs-site", Agent: "copilot", Status: "stopped", Workspace: "/home/dev/docs", Created: "3d"},
		{Name: "scratch", Agent: "shell", Status: "stopped", Created: "6d"},
		{Name: "ml-pipeline", Agent: "opencode", Status: "running", Workspace: "/home/dev/ml", Created: "12m"},
	} {
		sb := sb
		f.sandboxes[sb.Name] = &sb
	}
	return f
}

// NewFake returns an empty Fake with no artificial delay.
func NewFake(sbs ...Sandbox) *Fake {
	f := &Fake{sandboxes: map[string]*Sandbox{}}
	for _, sb := range sbs {
		sb := sb
		f.sandboxes[sb.Name] = &sb
	}
	return f
}

func (f *Fake) record(format string, a ...any) {
	f.Calls = append(f.Calls, fmt.Sprintf(format, a...))
}

func (f *Fake) sleep() {
	if f.Delay > 0 {
		time.Sleep(f.Delay)
	}
}

func (f *Fake) Cloud() bool { return f.cloud }

func (f *Fake) WithCloud(cloud bool) Client {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cloud = cloud
	return f
}

func (f *Fake) get(name string) (*Sandbox, error) {
	sb, ok := f.sandboxes[name]
	if !ok {
		return nil, fmt.Errorf("sandbox %q not found", name)
	}
	return sb, nil
}

func (f *Fake) List(ctx context.Context) ([]Sandbox, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Sandbox, 0, len(f.sandboxes))
	for _, sb := range f.sandboxes {
		if f.cloud != strings.HasPrefix(sb.Name, "cloud-") {
			continue
		}
		cp := *sb
		cp.Ports = append([]string(nil), sb.Ports...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *Fake) Inspect(ctx context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sb, err := f.get(name)
	if err != nil {
		return "", err
	}
	ports := "[]"
	if len(sb.Ports) > 0 {
		ports = `["` + strings.Join(sb.Ports, `", "`) + `"]`
	}
	return fmt.Sprintf(`{
  "name": %q,
  "agent": %q,
  "status": %q,
  "workspace": %q,
  "ports": %s,
  "template": "docker/sandbox-templates:%s",
  "resources": {
    "cpus": 4,
    "memory": "8GiB"
  },
  "network": {
    "policy": "default",
    "deny_all": false
  },
  "created": %q
}
`, sb.Name, sb.Agent, sb.CleanStatus(), sb.Workspace, ports, sb.Agent, sb.Created), nil
}

func (f *Fake) Ports(ctx context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sb, err := f.get(name)
	if err != nil {
		return "", err
	}
	if len(sb.Ports) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("HOST                SANDBOX   PROTOCOL\n")
	for _, p := range sb.Ports {
		host, rest, _ := strings.Cut(p, "->")
		port, proto, _ := strings.Cut(rest, "/")
		fmt.Fprintf(&b, "%-19s %-9s %s\n", host, port, proto)
	}
	return b.String(), nil
}

func (f *Fake) PolicyLog(ctx context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.get(name); err != nil {
		return "", err
	}
	return `TIME      ACTION   HOST                        RULE
14:02:11  allow    api.anthropic.com:443       default-allow
14:02:13  allow    registry.npmjs.org:443      package-managers
14:02:19  allow    github.com:443              default-allow
14:03:40  deny     telemetry.example.com:443   default-deny
14:05:02  allow    proxy.golang.org:443        package-managers
`, nil
}

func (f *Fake) DiskUsage(ctx context.Context) (string, error) {
	return `TYPE        TOTAL   ACTIVE   SIZE      RECLAIMABLE
Sandboxes   5       3        12.4GB    3.1GB (25%)
Templates   4       4        6.8GB     0B (0%)
Volumes     2       1        1.2GB     640MB (53%)
`, nil
}

func (f *Fake) Version(ctx context.Context) (string, error) {
	return "Client: sbx v0.0.0-demo\nServer: sandboxd v0.0.0-demo\n", nil
}

func (f *Fake) Start(ctx context.Context, name string) error {
	f.sleep()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("start %s", name)
	sb, err := f.get(name)
	if err != nil {
		return err
	}
	sb.Status = "running"
	return nil
}

func (f *Fake) Stop(ctx context.Context, names ...string) error {
	f.sleep()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("stop %s", strings.Join(names, " "))
	for _, n := range names {
		sb, err := f.get(n)
		if err != nil {
			return err
		}
		sb.Status = "stopped"
	}
	return nil
}

func (f *Fake) Remove(ctx context.Context, names ...string) error {
	f.sleep()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("rm %s", strings.Join(names, " "))
	for _, n := range names {
		if _, err := f.get(n); err != nil {
			return err
		}
		delete(f.sandboxes, n)
	}
	return nil
}

func (f *Fake) Create(ctx context.Context, o CreateOptions) error {
	f.sleep()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("create %s %s %s", o.Name, o.Agent, strings.Join(o.Paths, " "))
	name := o.Name
	if name == "" {
		name = fmt.Sprintf("%s-%d", o.Agent, len(f.sandboxes)+1)
	}
	if f.cloud && !strings.HasPrefix(name, "cloud-") {
		name = "cloud-" + name
	}
	if _, ok := f.sandboxes[name]; ok {
		return fmt.Errorf("sandbox %q already exists", name)
	}
	f.sandboxes[name] = &Sandbox{Name: name, Agent: o.Agent, Status: "stopped", Workspace: strings.Join(o.Paths, ", "), Created: "0s"}
	return nil
}

func (f *Fake) PublishPort(ctx context.Context, name, spec string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("port publish %s %s", name, spec)
	sb, err := f.get(name)
	if err != nil {
		return err
	}
	host, sbPort, ok := strings.Cut(spec, ":")
	if !ok {
		host, sbPort = spec, spec
	}
	sb.Ports = append(sb.Ports, fmt.Sprintf("127.0.0.1:%s->%s/tcp4", host, sbPort))
	return nil
}

func (f *Fake) UnpublishPort(ctx context.Context, name, spec string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("port unpublish %s %s", name, spec)
	sb, err := f.get(name)
	if err != nil {
		return err
	}
	host, sbPort, ok := strings.Cut(spec, ":")
	if !ok {
		host, sbPort = spec, spec
	}
	needle := ":" + host + "->" + sbPort + "/"
	kept := sb.Ports[:0]
	for _, p := range sb.Ports {
		if !strings.Contains(p, needle) {
			kept = append(kept, p)
		}
	}
	sb.Ports = kept
	return nil
}

func (f *Fake) AttachCmd(name string) *exec.Cmd {
	return exec.Command("sh", "-c", fmt.Sprintf("echo '[demo] would run: sbx run --name %s'; printf 'press enter to return to lazysbx '; read _", name))
}

func (f *Fake) ShellCmd(name string) *exec.Cmd {
	return exec.Command("sh", "-c", fmt.Sprintf("echo '[demo] would run: sbx exec -it %s bash'; printf 'press enter to return to lazysbx '; read _", name))
}
