// Package ui implements the lazysbx terminal UI.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jeremyckahn/lazysbx/internal/sbx"
)

type tab int

const (
	tabInfo tab = iota
	tabPorts
	tabNetwork
	tabDisk
	numTabs
)

func (t tab) String() string {
	return [...]string{"Info", "Ports", "Network", "Disk"}[t]
}

type focus int

const (
	focusList focus = iota
	focusDetail
)

type modalKind int

const (
	modalNone modalKind = iota
	modalConfirm
	modalForm
	modalHelp
	modalError
)

// Options configures the UI.
type Options struct {
	RefreshInterval time.Duration
	Demo            bool
}

// Model is the root Bubble Tea model.
type Model struct {
	client sbx.Client
	opts   Options

	width, height int

	sandboxes []sbx.Sandbox
	visible   []int // indices into sandboxes after filtering
	cursor    int
	selected  string // name of the selected sandbox, kept across refreshes
	// pendingSelect is a sandbox to select as soon as it appears in the list
	// (e.g. one that is being created).
	pendingSelect string
	lists         *listState
	loaded        bool
	listErr       error

	filter      textinput.Model
	filtering   bool
	filterValue string

	focus     focus
	tab       tab
	detail    viewport.Model
	detailKey string // what the detail viewport currently shows / is loading
	detailBuf string

	version string

	spinner spinner.Model
	busy    map[string]bool
	status  string
	statusT time.Time

	modal      modalKind
	confirmMsg string
	confirmCmd tea.Cmd
	form       form
	errText    string
}

type form struct {
	title  string
	labels []string
	inputs []textinput.Model
	idx    int
	submit func(vals []string) tea.Cmd
}

// New creates the root model.
func New(client sbx.Client, opts Options) Model {
	if opts.RefreshInterval <= 0 {
		opts.RefreshInterval = 3 * time.Second
	}
	fi := textinput.New()
	fi.Prompt = "/"
	fi.Placeholder = "filter"
	fi.Cursor.SetMode(cursor.CursorStatic)
	sp := spinner.New()
	sp.Spinner = spinner.Line
	sp.Style = busyStyle
	return Model{
		client:  client,
		opts:    opts,
		filter:  fi,
		detail:  viewport.New(0, 0),
		spinner: sp,
		busy:    map[string]bool{},
		lists:   &listState{},
	}
}

// listState orders `sbx ls` requests so that a slow, older response can never
// overwrite a newer one, and so that ticks don't pile up requests. It is a
// pointer so that Init (value receiver) can update it too.
type listState struct {
	requested int // seq of the newest request sent
	applied   int // seq of the newest response applied
}

func (l *listState) inFlight() bool { return l.requested > l.applied }

// ---- messages ----

type listMsg struct {
	seq       int
	sandboxes []sbx.Sandbox
	err       error
	cloud     bool
}

type detailMsg struct {
	key     string
	content string
}

type versionMsg string

type tickMsg time.Time

type opDoneMsg struct {
	desc  string
	names []string // sandboxes the operation marked busy
	err   error
}

type execDoneMsg struct{ err error }

// selectMsg selects the named sandbox once it shows up in the list.
type selectMsg string

// ---- commands ----

const cmdTimeout = 60 * time.Second

func (m Model) fetchList() tea.Cmd {
	c := m.client
	m.lists.requested++
	seq := m.lists.requested
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sbs, err := c.List(ctx)
		return listMsg{seq: seq, sandboxes: sbs, err: err, cloud: c.Cloud()}
	}
}

func (m Model) fetchVersion() tea.Cmd {
	c := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		v, err := c.Version(ctx)
		if err != nil {
			return versionMsg("unavailable")
		}
		return versionMsg(firstVersion(v))
	}
}

// firstVersion extracts something like "v0.4.1" from version output.
func firstVersion(out string) string {
	for _, f := range strings.Fields(out) {
		if len(f) > 1 && (f[0] == 'v' || (f[0] >= '0' && f[0] <= '9')) && strings.Contains(f, ".") {
			return f
		}
	}
	line := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	if line == "" {
		return "unknown"
	}
	return line
}

func tick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) detailKeyFor() string {
	sb, ok := m.current()
	if m.tab == tabDisk {
		return "disk"
	}
	if !ok {
		return ""
	}
	return m.tab.String() + "\x00" + sb.Name
}

func (m Model) fetchDetail() tea.Cmd {
	key := m.detailKeyFor()
	if key == "" {
		return nil
	}
	c := m.client
	t := m.tab
	sb, _ := m.current()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var out string
		var err error
		switch t {
		case tabInfo:
			out, err = c.Inspect(ctx, sb.Name)
			out = summary(sb) + "\n" + headStyle.Render("sbx inspect") + "\n" + orErr(out, err, "")
		case tabPorts:
			out, err = c.Ports(ctx, sb.Name)
			out = orErr(out, err, "No published ports.\n\nPress "+keyStyle.Render("p")+" to publish one.")
		case tabNetwork:
			out, err = c.PolicyLog(ctx, sb.Name)
			out = orErr(out, err, "No network activity logged.")
		case tabDisk:
			out, err = c.DiskUsage(ctx)
			out = orErr(out, err, "No disk usage data.")
		}
		return detailMsg{key: key, content: out}
	}
}

func orErr(out string, err error, empty string) string {
	if err != nil {
		return errStyle.Render("error: ") + err.Error()
	}
	if strings.TrimSpace(out) == "" {
		return mutedStyle.Render(empty)
	}
	return strings.TrimRight(out, "\n")
}

func summary(sb sbx.Sandbox) string {
	row := func(k, v string) string {
		if v == "" {
			v = mutedStyle.Render("—")
		}
		return labelStyle.Render(fmt.Sprintf("%-10s", k)) + " " + v
	}
	ports := strings.Join(sb.Ports, "\n           ")
	return strings.Join([]string{
		row("Name", sb.Name),
		row("Agent", sb.Agent),
		row("Status", statusStyle(sb).Render(sb.CleanStatus())),
		row("Ports", ports),
		row("Workspace", sb.Workspace),
		row("Created", sb.Created),
	}, "\n") + "\n"
}

// runOp marks names busy and runs fn in the background.
func (m *Model) runOp(desc string, names []string, fn func(ctx context.Context) error) tea.Cmd {
	for _, n := range names {
		m.busy[n] = true
	}
	m.setStatus(desc + "…")
	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		return opDoneMsg{desc: desc, names: names, err: fn(ctx)}
	})
}

func (m *Model) setStatus(s string) {
	m.status = s
	m.statusT = time.Now()
}

// ---- tea.Model ----

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.fetchList(), m.fetchVersion(), tick(m.opts.RefreshInterval))
}

func (m Model) current() (sbx.Sandbox, bool) {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return sbx.Sandbox{}, false
	}
	return m.sandboxes[m.visible[m.cursor]], true
}

func (m *Model) applyFilter() {
	q := strings.ToLower(m.filterValue)
	m.visible = m.visible[:0]
	for i, sb := range m.sandboxes {
		hay := strings.ToLower(sb.Name + " " + sb.Agent + " " + sb.Status + " " + sb.Workspace)
		if q == "" || strings.Contains(hay, q) {
			m.visible = append(m.visible, i)
		}
	}
	// Keep the selection on the same sandbox if it is still visible, or move
	// it to a pending one once that shows up.
	m.cursor = min(m.cursor, max(0, len(m.visible)-1))
	want := m.selected
	for _, idx := range m.visible {
		if m.pendingSelect != "" && m.sandboxes[idx].Name == m.pendingSelect {
			want, m.pendingSelect = m.pendingSelect, ""
			break
		}
	}
	for i, idx := range m.visible {
		if m.sandboxes[idx].Name == want {
			m.cursor = i
			break
		}
	}
	if sb, ok := m.current(); ok {
		m.selected = sb.Name
	}
}

// selectionChanged reloads the detail panel if it now points at something else.
func (m *Model) selectionChanged() tea.Cmd {
	if sb, ok := m.current(); ok {
		m.selected = sb.Name
	}
	key := m.detailKeyFor()
	if key == m.detailKey {
		return nil
	}
	m.detailKey = key
	m.detail.GotoTop()
	if key == "" {
		m.detailBuf = ""
		m.detail.SetContent("")
		return nil
	}
	m.detailBuf = mutedStyle.Render("loading…")
	m.detail.SetContent(m.detailBuf)
	return m.fetchDetail()
}

func (m *Model) moveCursor(delta int) tea.Cmd {
	if len(m.visible) == 0 {
		return nil
	}
	m.cursor = max(0, min(len(m.visible)-1, m.cursor+delta))
	m.pendingSelect = "" // the user picked something themselves
	return m.selectionChanged()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layoutDetail()
		m.detail.SetContent(m.detailBuf)
		return m, nil

	case listMsg:
		if msg.cloud != m.client.Cloud() {
			return m, nil // stale result from before a local/cloud switch
		}
		if msg.seq < m.lists.applied {
			return m, nil // an older request that finished after a newer one
		}
		m.lists.applied = msg.seq
		m.loaded = true
		m.listErr = msg.err
		if msg.err == nil {
			m.sandboxes = msg.sandboxes
		}
		m.applyFilter()
		return m, m.selectionChanged()

	case detailMsg:
		if msg.key != m.detailKey {
			return m, nil
		}
		m.detailBuf = msg.content
		m.detail.SetContent(m.detailBuf)
		return m, nil

	case versionMsg:
		m.version = string(msg)
		return m, nil

	case tickMsg:
		cmds := []tea.Cmd{tick(m.opts.RefreshInterval)}
		if m.lists.inFlight() {
			return m, tea.Batch(cmds...) // the last refresh hasn't come back yet
		}
		cmds = append(cmds, m.fetchList())
		if m.detailKey != "" && m.tab != tabInfo {
			cmds = append(cmds, m.fetchDetail())
		}
		return m, tea.Batch(cmds...)

	case spinner.TickMsg:
		if len(m.busy) == 0 {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case opDoneMsg:
		for _, n := range msg.names {
			delete(m.busy, n)
		}
		if msg.err != nil {
			m.pendingSelect = "" // a failed create won't show up
			m.setStatus("")
			m.showError(msg.err.Error())
		} else {
			m.setStatus(msg.desc + " ✓")
		}
		m.detailKey = "" // the list refresh reloads the detail panel
		return m, m.fetchList()

	case selectMsg:
		m.pendingSelect = string(msg)
		return m, nil

	case startOpMsg:
		return m, m.runOp(msg.desc, msg.names, msg.fn)

	case execDoneMsg:
		if msg.err != nil {
			m.showError(msg.err.Error())
		}
		m.detailKey = ""
		return m, m.fetchList()

	case tea.KeyMsg:
		return m.handleKey(msg)

	case tea.MouseMsg:
		return m.handleMouse(msg)
	}
	return m, nil
}

func (m *Model) showError(s string) {
	m.modal = modalError
	m.errText = s
}

func (m *Model) layoutDetail() {
	_, rightW, bodyH := m.dims()
	m.detail.Width = max(1, rightW-2)
	m.detail.Height = max(1, bodyH-2)
}

// dims returns the left column width, right column width and body height.
func (m Model) dims() (int, int, int) {
	leftW := max(30, min(56, m.width*2/5))
	if leftW > m.width-20 {
		leftW = max(10, m.width/2)
	}
	return leftW, m.width - leftW, max(3, m.height-1)
}
