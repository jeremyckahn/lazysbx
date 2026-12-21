package sbx

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type call struct {
	bin  string
	args []string
}

func fakeCLI(cloud bool, responses map[string]string, fail map[string]bool) (*CLI, *[]call) {
	var calls []call
	c := NewCLI("sbx", "zsh", cloud)
	c.run = func(ctx context.Context, bin string, args ...string) (string, error) {
		calls = append(calls, call{bin, args})
		key := strings.Join(args, " ")
		if fail[key] {
			return "", errors.New("boom")
		}
		return responses[key], nil
	}
	return c, &calls
}

func TestCLIArgs(t *testing.T) {
	ctx := context.Background()
	c, calls := fakeCLI(false, nil, nil)
	_ = c.Start(ctx, "a")
	_ = c.Stop(ctx, "a", "b")
	_ = c.Remove(ctx, "a")
	_ = c.Create(ctx, CreateOptions{Agent: "claude", Name: "n", Paths: []string{".", "/x"}})
	_ = c.Create(ctx, CreateOptions{Agent: "shell"})
	_ = c.PublishPort(ctx, "a", "8080:3000")
	_ = c.UnpublishPort(ctx, "a", "8080:3000")
	_, _ = c.Inspect(ctx, "a")
	_, _ = c.Ports(ctx, "a")
	_, _ = c.PolicyLog(ctx, "a")
	want := [][]string{
		{"run", "--detach", "--name", "a"},
		{"stop", "a", "b"},
		{"rm", "--force", "a"},
		{"create", "--name", "n", "claude", ".", "/x"},
		{"create", "shell"},
		{"port", "publish", "a", "8080:3000"},
		{"port", "unpublish", "a", "8080:3000"},
		{"inspect", "a"},
		{"port", "ls", "a"},
		{"policy", "log", "a"},
	}
	if len(*calls) != len(want) {
		t.Fatalf("got %d calls, want %d", len(*calls), len(want))
	}
	for i, w := range want {
		if !reflect.DeepEqual((*calls)[i].args, w) {
			t.Errorf("call %d: got %v want %v", i, (*calls)[i].args, w)
		}
	}
}

func TestCLICloudPrefix(t *testing.T) {
	c, calls := fakeCLI(true, nil, nil)
	_ = c.Stop(context.Background(), "a")
	if got := (*calls)[0].args; !reflect.DeepEqual(got, []string{"--cloud", "stop", "a"}) {
		t.Errorf("got %v", got)
	}
	if got := c.AttachCmd("a").Args; !reflect.DeepEqual(got, []string{"sbx", "--cloud", "attach", "a"}) {
		t.Errorf("attach: got %v", got)
	}
	local := c.WithCloud(false).(*CLI)
	if got := local.AttachCmd("a").Args; !reflect.DeepEqual(got, []string{"sbx", "run", "--name", "a"}) {
		t.Errorf("local attach: got %v", got)
	}
	if got := local.ShellCmd("a").Args; !reflect.DeepEqual(got, []string{"sbx", "exec", "-it", "a", "zsh"}) {
		t.Errorf("shell: got %v", got)
	}
	if !c.Cloud() || local.Cloud() {
		t.Error("WithCloud must not mutate the original client")
	}
}

func TestCLIListJSON(t *testing.T) {
	c, _ := fakeCLI(false, map[string]string{"ls --format json": `[{"name":"a","status":"running"}]`}, nil)
	sbs, err := c.List(context.Background())
	if err != nil || len(sbs) != 1 || sbs[0].Name != "a" {
		t.Fatalf("got %v, %v", sbs, err)
	}
}

func TestCLIListFallsBackToTable(t *testing.T) {
	c, _ := fakeCLI(false, map[string]string{
		"ls": "SANDBOX  AGENT   STATUS\nfoo      claude  running\n",
	}, map[string]bool{"ls --format json": true})
	sbs, err := c.List(context.Background())
	if err != nil || len(sbs) != 1 || sbs[0].Name != "foo" || sbs[0].Agent != "claude" {
		t.Fatalf("got %v, %v", sbs, err)
	}
}

func TestCLIListError(t *testing.T) {
	c, _ := fakeCLI(false, nil, map[string]bool{"ls --format json": true, "ls": true})
	if _, err := c.List(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestRunCommandError(t *testing.T) {
	_, err := runCommand(context.Background(), "sh", "-c", "echo nope >&2; exit 3")
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("expected stderr in error, got %v", err)
	}
}
