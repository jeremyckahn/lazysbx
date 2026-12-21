package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jeremyckahn/lazysbx/internal/sbx"
)

func (m Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// Fast typing or key repeat can deliver several runes in one message;
	// outside text inputs, treat each rune as its own keypress.
	if k.Type == tea.KeyRunes && len(k.Runes) > 1 && !k.Paste && !m.filtering && m.modal != modalForm {
		var cmds []tea.Cmd
		var model tea.Model = m
		for _, r := range k.Runes {
			var cmd tea.Cmd
			model, cmd = model.(Model).handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: k.Alt})
			cmds = append(cmds, cmd)
		}
		return model, tea.Batch(cmds...)
	}

	switch m.modal {
	case modalHelp, modalError:
		switch k.String() {
		case "esc", "enter", "q", "?", " ":
			m.modal = modalNone
		}
		return m, nil
	case modalConfirm:
		switch k.String() {
		case "y", "Y", "enter":
			m.modal = modalNone
			return m, m.confirmCmd
		case "n", "N", "esc", "q":
			m.modal = modalNone
		}
		return m, nil
	case modalForm:
		return m.handleFormKey(k)
	}

	if m.filtering {
		switch k.String() {
		case "esc":
			m.filtering = false
			m.filter.Blur()
			m.filter.SetValue("")
			m.filterValue = ""
		case "enter":
			m.filtering = false
			m.filter.Blur()
		case "up", "ctrl+p":
			return m, m.moveCursor(-1)
		case "down", "ctrl+n":
			return m, m.moveCursor(1)
		default:
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(k)
			m.filterValue = m.filter.Value()
			m.applyFilter()
			return m, tea.Batch(cmd, m.selectionChanged())
		}
		m.applyFilter()
		return m, m.selectionChanged()
	}

	sb, hasSel := m.current()

	switch k.String() {
	case "q":
		return m, tea.Quit
	case "?":
		m.modal = modalHelp
		return m, nil
	case "esc":
		if m.filterValue != "" {
			m.filter.SetValue("")
			m.filterValue = ""
			m.applyFilter()
			return m, m.selectionChanged()
		}
		m.focus = focusList
		return m, nil
	case "/":
		m.filtering = true
		m.focus = focusList
		return m, m.filter.Focus()
	case "tab", "shift+tab":
		if m.focus == focusList {
			m.focus = focusDetail
		} else {
			m.focus = focusList
		}
		return m, nil
	case "h", "left":
		m.focus = focusList
		return m, nil
	case "l", "right":
		m.focus = focusDetail
		return m, nil
	case "]":
		m.tab = (m.tab + 1) % numTabs
		return m, m.selectionChanged()
	case "[":
		m.tab = (m.tab + numTabs - 1) % numTabs
		return m, m.selectionChanged()
	case "1", "2", "3", "4":
		m.tab = tab(k.String()[0] - '1')
		return m, m.selectionChanged()
	case "r":
		m.detailKey = ""
		m.setStatus("Refreshed")
		return m, tea.Batch(m.fetchList(), m.selectionChanged(), m.fetchVersion())
	case "C":
		m.client = m.client.WithCloud(!m.client.Cloud())
		m.sandboxes, m.visible, m.cursor, m.loaded = nil, nil, 0, false
		m.detailKey = ""
		mode := "local"
		if m.client.Cloud() {
			mode = "cloud"
		}
		m.setStatus("Switched to " + mode + " sandboxes")
		return m, tea.Batch(m.fetchList(), m.selectionChanged())
	case "n":
		return m, m.openCreateForm()
	case "ctrl+d", "pgdown":
		m.detail.HalfViewDown()
		return m, nil
	case "ctrl+u", "pgup":
		m.detail.HalfViewUp()
		return m, nil
	}

	if m.focus == focusDetail {
		switch k.String() {
		case "j", "down":
			m.detail.ScrollDown(1)
		case "k", "up":
			m.detail.ScrollUp(1)
		case "g", "home":
			m.detail.GotoTop()
		case "G", "end":
			m.detail.GotoBottom()
		}
	} else {
		switch k.String() {
		case "j", "down":
			return m, m.moveCursor(1)
		case "k", "up":
			return m, m.moveCursor(-1)
		case "g", "home":
			return m, m.moveCursor(-len(m.visible))
		case "G", "end":
			return m, m.moveCursor(len(m.visible))
		}
	}

	switch k.String() {
	case "D":
		return m, m.confirmPrune()
	}

	if !hasSel {
		return m, nil
	}
	if m.busy[sb.Name] {
		m.setStatus(sb.Name + " is busy")
		return m, nil
	}
	name := sb.Name
	c := m.client

	switch k.String() {
	case "enter", "a":
		return m, tea.ExecProcess(c.AttachCmd(name), func(err error) tea.Msg { return execDoneMsg{err} })
	case "x", "e":
		return m, tea.ExecProcess(c.ShellCmd(name), func(err error) tea.Msg { return execDoneMsg{err} })
	case "s":
		if sb.Running() {
			return m, m.runOp("Stopping "+name, []string{name}, func(ctx context.Context) error { return c.Stop(ctx, name) })
		}
		return m, m.runOp("Starting "+name, []string{name}, func(ctx context.Context) error { return c.Start(ctx, name) })
	case "S":
		return m, m.runOp("Starting "+name, []string{name}, func(ctx context.Context) error { return c.Start(ctx, name) })
	case "d":
		m.modal = modalConfirm
		m.confirmMsg = fmt.Sprintf("Remove sandbox %s?\nThis cannot be undone.", keyStyle.Render(name))
		m.confirmCmd = m.deferBusy([]string{name}, "Removing "+name, func(ctx context.Context) error { return c.Remove(ctx, name) })
		return m, nil
	case "p":
		return m, m.openPortForm(name, true)
	case "P":
		return m, m.openPortForm(name, false)
	}
	return m, nil
}

// deferBusy is like runOp, but marks the sandboxes busy only when the returned
// command actually runs (e.g. after a confirmation).
func (m *Model) deferBusy(names []string, desc string, fn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		return startOpMsg{names: names, desc: desc, fn: fn}
	}
}

type startOpMsg struct {
	names []string
	desc  string
	fn    func(ctx context.Context) error
}

func (m *Model) confirmPrune() tea.Cmd {
	var stopped []string
	for _, sb := range m.sandboxes {
		if !sb.Running() && !m.busy[sb.Name] {
			stopped = append(stopped, sb.Name)
		}
	}
	if len(stopped) == 0 {
		m.setStatus("No stopped sandboxes to remove")
		return nil
	}
	c := m.client
	m.modal = modalConfirm
	m.confirmMsg = fmt.Sprintf("Remove %d stopped sandbox(es)?\n\n  %s", len(stopped), strings.Join(stopped, "\n  "))
	m.confirmCmd = m.deferBusy(stopped, "Removing stopped sandboxes", func(ctx context.Context) error {
		return c.Remove(ctx, stopped...)
	})
	return nil
}

func newInput(placeholder, value string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = placeholder
	ti.SetValue(value)
	ti.CharLimit = 256
	ti.Cursor.SetMode(cursor.CursorStatic)
	return ti
}

func (m *Model) openForm(f form) tea.Cmd {
	m.modal = modalForm
	m.form = f
	m.form.idx = 0
	for i := range m.form.inputs {
		m.form.inputs[i].Blur()
	}
	return m.form.inputs[0].Focus()
}

func (m *Model) openCreateForm() tea.Cmd {
	c := m.client
	return m.openForm(form{
		title:  "New sandbox",
		labels: []string{"Agent", "Name (optional)", "Workspace path(s) (optional, space-separated)"},
		inputs: []textinput.Model{
			newInput("claude, codex, copilot, cursor, opencode, shell…", "claude"),
			newInput("my-project", ""),
			newInput(".", "."),
		},
		submit: func(v []string) tea.Cmd {
			opts := sbx.CreateOptions{Agent: strings.TrimSpace(v[0]), Name: strings.TrimSpace(v[1]), Paths: strings.Fields(v[2])}
			if opts.Agent == "" {
				return func() tea.Msg {
					return opDoneMsg{desc: "Create", err: fmt.Errorf("an agent is required")}
				}
			}
			label := opts.Name
			if label == "" {
				label = opts.Agent
			}
			op := m.deferBusy([]string{"\x00create"}, "Creating "+label, func(ctx context.Context) error { return c.Create(ctx, opts) })
			if opts.Name == "" {
				return op
			}
			return tea.Sequence(func() tea.Msg { return selectMsg(opts.Name) }, op)
		},
	})
}

func (m *Model) openPortForm(name string, publish bool) tea.Cmd {
	c := m.client
	title, verb := "Publish port on "+name, "Publishing"
	if !publish {
		title, verb = "Unpublish port on "+name, "Unpublishing"
	}
	return m.openForm(form{
		title:  title,
		labels: []string{"[[HOST_IP:]HOST_PORT:]SANDBOX_PORT[/PROTOCOL]"},
		inputs: []textinput.Model{newInput("8080:3000", "")},
		submit: func(v []string) tea.Cmd {
			spec := strings.TrimSpace(v[0])
			if spec == "" {
				return nil
			}
			return m.deferBusy([]string{name}, fmt.Sprintf("%s %s on %s", verb, spec, name), func(ctx context.Context) error {
				if publish {
					return c.PublishPort(ctx, name, spec)
				}
				return c.UnpublishPort(ctx, name, spec)
			})
		},
	})
}

func (m Model) handleFormKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.form
	switch k.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "tab", "down":
		return m, f.focusIdx((f.idx + 1) % len(f.inputs))
	case "shift+tab", "up":
		return m, f.focusIdx((f.idx + len(f.inputs) - 1) % len(f.inputs))
	case "enter":
		if f.idx < len(f.inputs)-1 {
			return m, f.focusIdx(f.idx + 1)
		}
		vals := make([]string, len(f.inputs))
		for i, in := range f.inputs {
			vals[i] = in.Value()
		}
		m.modal = modalNone
		return m, f.submit(vals)
	}
	var cmd tea.Cmd
	f.inputs[f.idx], cmd = f.inputs[f.idx].Update(k)
	return m, cmd
}

func (f *form) focusIdx(i int) tea.Cmd {
	f.inputs[f.idx].Blur()
	f.idx = i
	return f.inputs[i].Focus()
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.modal != modalNone {
		return m, nil
	}
	leftW, _, _ := m.dims()
	inLeft := msg.X < leftW
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inLeft {
			return m, m.moveCursor(-1)
		}
		m.detail.ScrollUp(3)
	case tea.MouseButtonWheelDown:
		if inLeft {
			return m, m.moveCursor(1)
		}
		m.detail.ScrollDown(3)
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if !inLeft {
			m.focus = focusDetail
			return m, nil
		}
		m.focus = focusList
		row := msg.Y - m.listTop()
		if row >= 0 && row < len(m.visible)-m.listOffset() {
			m.cursor = row + m.listOffset()
			return m, m.selectionChanged()
		}
	}
	return m, nil
}
