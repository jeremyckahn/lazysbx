package ui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/jeremyckahn/lazysbx/internal/sbx"
)

// drain runs cmd and feeds resulting messages back into the model until
// quiescent. Timer-driven messages are dropped so tests do not loop forever.
func drain(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 500 {
			t.Fatal("too many steps draining commands")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		switch msg := msg.(type) {
		case nil, tickMsg, spinner.TickMsg:
			continue
		case tea.BatchMsg:
			queue = append(queue, msg...)
			continue
		case tea.QuitMsg:
			continue
		}
		// tea.Sequence produces an unexported []tea.Cmd message.
		if rv := reflect.ValueOf(msg); rv.Kind() == reflect.Slice && rv.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)) {
			for i := 0; i < rv.Len(); i++ {
				queue = append(queue, rv.Index(i).Interface().(tea.Cmd))
			}
			continue
		}
		var next tea.Model
		next, c = m.Update(msg)
		m = next.(Model)
		queue = append(queue, c)
	}
	return m
}

func send(t *testing.T, m Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		next, cmd := m.Update(msg)
		m = drain(t, next.(Model), cmd)
	}
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeText(t *testing.T, m Model, s string) Model {
	for _, r := range s {
		m = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func setup(t *testing.T, sbs ...sbx.Sandbox) (Model, *sbx.Fake) {
	t.Helper()
	f := sbx.NewFake(sbs...)
	m := New(f, Options{RefreshInterval: time.Millisecond})
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	m = drain(t, m, m.Init())
	return m, f
}

func screen(m Model) string { return ansi.Strip(m.View()) }

var sample = []sbx.Sandbox{
	{Name: "alpha", Agent: "claude", Status: "running"},
	{Name: "beta", Agent: "codex", Status: "stopped"},
	{Name: "gamma", Agent: "shell", Status: "stopped"},
}

func TestRendersSandboxes(t *testing.T) {
	m, _ := setup(t, sample...)
	s := screen(m)
	for _, want := range []string{"Sandboxes (3)", "alpha", "beta", "gamma", "1 running", "2 stopped", "Info", "sbx inspect"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen missing %q:\n%s", want, s)
		}
	}
	for i, l := range strings.Split(m.View(), "\n") {
		if w := ansi.StringWidth(l); w != 120 {
			t.Errorf("line %d has width %d, want 120", i, w)
		}
	}
}

func TestNavigationAndStartStop(t *testing.T) {
	m, f := setup(t, sample...)
	m = send(t, m, key("j"))
	if sb, _ := m.current(); sb.Name != "beta" {
		t.Fatalf("selected %q, want beta", sb.Name)
	}
	m = send(t, m, key("s"))
	if got := strings.Join(f.Calls, ";"); got != "start beta" {
		t.Fatalf("calls = %q", got)
	}
	if sb, _ := m.current(); !sb.Running() {
		t.Error("beta should be running after refresh")
	}
	m = send(t, m, key("s"))
	if f.Calls[len(f.Calls)-1] != "stop beta" {
		t.Fatalf("calls = %v", f.Calls)
	}
	m = send(t, m, key("G"))
	if sb, _ := m.current(); sb.Name != "gamma" {
		t.Fatalf("G selected %q", sb.Name)
	}
	m = send(t, m, key("g"))
	if sb, _ := m.current(); sb.Name != "alpha" {
		t.Fatalf("g selected %q", sb.Name)
	}
}

func TestRemoveRequiresConfirmation(t *testing.T) {
	m, f := setup(t, sample...)
	m = send(t, m, key("d"))
	if m.modal != modalConfirm || !strings.Contains(screen(m), "Remove sandbox alpha?") {
		t.Fatal("expected confirmation modal")
	}
	m = send(t, m, key("n"))
	if len(f.Calls) != 0 || m.modal != modalNone {
		t.Fatalf("cancel should not remove; calls=%v", f.Calls)
	}
	m = send(t, m, key("d"), key("y"))
	if strings.Join(f.Calls, ";") != "rm alpha" {
		t.Fatalf("calls = %v", f.Calls)
	}
	if len(m.sandboxes) != 2 {
		t.Errorf("expected 2 sandboxes after removal, got %d", len(m.sandboxes))
	}
	if sb, _ := m.current(); sb.Name != "beta" {
		t.Errorf("selection should move to beta, got %q", sb.Name)
	}
}

func TestPruneRemovesStopped(t *testing.T) {
	m, f := setup(t, sample...)
	m = send(t, m, key("D"), key("y"))
	if strings.Join(f.Calls, ";") != "rm beta gamma" {
		t.Fatalf("calls = %v", f.Calls)
	}
	if len(m.sandboxes) != 1 {
		t.Errorf("got %d sandboxes", len(m.sandboxes))
	}
}

func TestFilter(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, key("/"))
	m = typeText(t, m, "codex")
	if len(m.visible) != 1 {
		t.Fatalf("visible = %d, want 1", len(m.visible))
	}
	m = send(t, m, key("enter"))
	if sb, _ := m.current(); sb.Name != "beta" {
		t.Errorf("selected %q", sb.Name)
	}
	if !strings.Contains(screen(m), `1/3 matching "codex"`) {
		t.Error("title should show filter")
	}
	m = send(t, m, key("esc"))
	if len(m.visible) != 3 {
		t.Errorf("esc should clear filter, visible = %d", len(m.visible))
	}
	if sb, _ := m.current(); sb.Name != "beta" {
		t.Errorf("selection should stay on beta, got %q", sb.Name)
	}
}

func TestEmptyState(t *testing.T) {
	m, _ := setup(t)
	if !strings.Contains(screen(m), "no sandboxes yet") {
		t.Fatal("expected empty state")
	}
}

func TestCreateForm(t *testing.T) {
	m, f := setup(t, sample...)
	m = send(t, m, key("n"), key("enter")) // keep agent "claude"
	m = typeText(t, m, "proj")
	m = send(t, m, key("enter"), key("enter")) // keep path "."
	if strings.Join(f.Calls, ";") != "create proj claude ." {
		t.Fatalf("calls = %v", f.Calls)
	}
	if sb, _ := m.current(); sb.Name != "proj" {
		t.Errorf("new sandbox should be selected, got %q", sb.Name)
	}
}

func TestPublishPort(t *testing.T) {
	m, f := setup(t, sample...)
	m = send(t, m, key("p"))
	m = typeText(t, m, "8080:3000")
	m = send(t, m, key("enter"))
	if strings.Join(f.Calls, ";") != "port publish alpha 8080:3000" {
		t.Fatalf("calls = %v", f.Calls)
	}
	m = send(t, m, key("2"))
	if !strings.Contains(screen(m), "8080") {
		t.Errorf("ports tab should list the port:\n%s", screen(m))
	}
}

func TestTabsAndHelp(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, key("]"))
	if m.tab != tabPorts {
		t.Fatalf("tab = %v", m.tab)
	}
	m = send(t, m, key("["), key("["))
	if m.tab != tabDisk || !strings.Contains(screen(m), "RECLAIMABLE") {
		t.Fatalf("tab = %v\n%s", m.tab, screen(m))
	}
	m = send(t, m, key("?"))
	if !strings.Contains(screen(m), "Keybindings") {
		t.Error("help should be shown")
	}
	m = send(t, m, key("esc"))
	if m.modal != modalNone {
		t.Error("esc should close help")
	}
}

func TestErrorsAreShown(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, opDoneMsg{desc: "x", names: []string{"alpha"}, err: errTest("kaboom")})
	if m.modal != modalError || !strings.Contains(screen(m), "kaboom") {
		t.Fatal("expected error modal")
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestStaleDetailIgnored(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, detailMsg{key: "Info\x00nope", content: "STALE"})
	if strings.Contains(screen(m), "STALE") {
		t.Error("stale detail content should be ignored")
	}
}

func TestSmallTerminal(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, tea.WindowSizeMsg{Width: 30, Height: 8})
	if !strings.Contains(m.View(), "too small") {
		t.Error("expected too-small message")
	}
}

func TestBatchedRunesAreSplit(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jj")})
	if sb, _ := m.current(); sb.Name != "gamma" {
		t.Fatalf("selected %q, want gamma", sb.Name)
	}
}

func TestPruneMarksAllBusy(t *testing.T) {
	m, _ := setup(t, sample...)
	m.confirmPrune()
	next, _ := m.Update(m.confirmCmd())
	m = next.(Model)
	if !m.busy["beta"] || !m.busy["gamma"] || m.busy["alpha"] {
		t.Fatalf("busy = %v", m.busy)
	}
	// While the rm runs, a second prune has nothing left to offer.
	m.modal = modalNone
	m.confirmCmd = nil
	m.confirmPrune()
	if m.confirmCmd != nil {
		t.Error("busy sandboxes were offered for removal again")
	}
}

func TestOlderListResponseIgnored(t *testing.T) {
	m, _ := setup(t, sample...)
	m.fetchList()
	m.fetchList()
	newer, older := m.lists.requested, m.lists.requested-1
	m = send(t, m, listMsg{seq: newer, sandboxes: sample[:1]})
	m = send(t, m, listMsg{seq: older, sandboxes: sample})
	if len(m.sandboxes) != 1 {
		t.Fatalf("older response overwrote newer one: %d sandboxes", len(m.sandboxes))
	}
}

func TestTickSkipsWhileListInFlight(t *testing.T) {
	m, _ := setup(t, sample...)
	m.fetchList() // never answered
	before := m.lists.requested
	next, _ := m.Update(tickMsg(time.Now()))
	if got := next.(Model).lists.requested; got != before {
		t.Errorf("tick started another list request while one was in flight")
	}
}

func TestPendingSelectionSurvivesRefresh(t *testing.T) {
	m, _ := setup(t, sample...)
	m = send(t, m, selectMsg("delta"))
	m.fetchList()
	m = send(t, m, listMsg{seq: m.lists.requested, sandboxes: sample})
	m.fetchList()
	withDelta := append(append([]sbx.Sandbox{}, sample...), sbx.Sandbox{Name: "delta", Status: "running"})
	m = send(t, m, listMsg{seq: m.lists.requested, sandboxes: withDelta})
	if sb, _ := m.current(); sb.Name != "delta" {
		t.Errorf("selected %q, want delta", sb.Name)
	}
}

func TestListErrorShownWithStaleList(t *testing.T) {
	m, _ := setup(t, sample...)
	m.fetchList()
	m = send(t, m, listMsg{seq: m.lists.requested, err: errTest("daemon down")})
	s := screen(m)
	if !strings.Contains(s, "refresh failed") || !strings.Contains(s, "alpha") {
		t.Errorf("expected stale list with error marker:\n%s", s)
	}
}
