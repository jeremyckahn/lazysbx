package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/jeremyckahn/lazysbx/internal/sbx"
)

const statusPanelH = 5

func statusStyle(sb sbx.Sandbox) lipgloss.Style {
	st := strings.ToLower(sb.CleanStatus())
	switch {
	case sb.Running():
		return runningStyle
	case strings.Contains(st, "stop") || strings.Contains(st, "exit"):
		return stoppedStyle
	default:
		return otherStyle
	}
}

func (m Model) listRows() int {
	_, _, bodyH := m.dims()
	return max(1, bodyH-statusPanelH-2)
}

// listTop is the screen row of the first sandbox row.
func (m Model) listTop() int { return statusPanelH + 1 }

func (m Model) listOffset() int {
	return max(0, m.cursor-m.listRows()+1)
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if m.width < 40 || m.height < 12 {
		return "Terminal too small for lazysbx (need at least 40x12)."
	}
	leftW, rightW, bodyH := m.dims()

	left := lipgloss.JoinVertical(lipgloss.Left,
		m.viewStatus(leftW),
		m.viewList(leftW, bodyH-statusPanelH),
	)
	right := m.viewDetail(rightW, bodyH)
	screen := lipgloss.JoinHorizontal(lipgloss.Top, left, right) + "\n" + m.viewFooter()

	switch m.modal {
	case modalHelp:
		screen = overlay(screen, m.viewHelp(), m.width, m.height)
	case modalConfirm:
		screen = overlay(screen, modalBox("Confirm", m.confirmMsg+"\n\n"+keyStyle.Render("y")+" yes   "+keyStyle.Render("n")+" no", colYellow, 50), m.width, m.height)
	case modalForm:
		screen = overlay(screen, m.viewForm(), m.width, m.height)
	case modalError:
		w := min(70, m.width-6)
		screen = overlay(screen, modalBox("Error", wrap(m.errText, w-4)+"\n\n"+mutedStyle.Render("press esc to dismiss"), colRed, w), m.width, m.height)
	}
	return screen
}

func (m Model) viewStatus(w int) string {
	mode := "local"
	if m.client.Cloud() {
		mode = "cloud"
	}
	running := 0
	for _, sb := range m.sandboxes {
		if sb.Running() {
			running++
		}
	}
	ver := m.version
	if ver == "" {
		ver = "…"
	}
	title := titleNormal.Render("Status")
	lines := []string{
		" " + headStyle.Render("lazysbx") + mutedStyle.Render(" · sbx "+ver),
		" " + labelStyle.Render("mode ") + mode + mutedStyle.Render("  (C to toggle)"),
		" " + runningStyle.Render(fmt.Sprintf("%d running", running)) + mutedStyle.Render(" · ") +
			stoppedStyle.Render(fmt.Sprintf("%d stopped", len(m.sandboxes)-running)),
	}
	if m.opts.Demo {
		lines[0] += " " + busyStyle.Render("[demo]")
	}
	return panel(title, strings.Join(lines, "\n"), w, statusPanelH, false)
}

func (m Model) viewList(w, h int) string {
	focused := m.focus == focusList
	title := "Sandboxes"
	if m.filterValue != "" {
		title += fmt.Sprintf(" (%d/%d matching %q)", len(m.visible), len(m.sandboxes), m.filterValue)
	} else if len(m.sandboxes) > 0 {
		title += fmt.Sprintf(" (%d)", len(m.sandboxes))
	}
	ts := titleNormal
	if focused {
		ts = titleActive
	}

	inner := w - 2
	var lines []string
	switch {
	case !m.loaded:
		lines = []string{mutedStyle.Render(" loading sandboxes…")}
	case m.listErr != nil && len(m.sandboxes) == 0:
		lines = append([]string{errStyle.Render(" could not list sandboxes:")}, strings.Split(wrap(m.listErr.Error(), inner-2), "\n")...)
		for i := 1; i < len(lines); i++ {
			lines[i] = " " + lines[i]
		}
	case len(m.visible) == 0 && m.filterValue != "":
		lines = []string{mutedStyle.Render(" no sandboxes match the filter")}
	case len(m.visible) == 0:
		lines = []string{mutedStyle.Render(" no sandboxes yet"), "", " press " + keyStyle.Render("n") + " to create one"}
	default:
		nameW, agentW := 4, 5
		for _, idx := range m.visible {
			nameW = max(nameW, ansi.StringWidth(m.sandboxes[idx].Name))
			agentW = max(agentW, ansi.StringWidth(m.sandboxes[idx].Agent))
		}
		nameW = min(nameW, max(8, inner/2))
		agentW = min(agentW, 12)
		off := m.listOffset()
		for i := off; i < len(m.visible) && i-off < m.listRows(); i++ {
			sb := m.sandboxes[m.visible[i]]
			st := statusStyle(sb)
			dot := st.Render("●")
			if m.busy[sb.Name] {
				dot = m.spinner.View()
			}
			status := sb.CleanStatus()
			if m.busy[sb.Name] {
				status = "working…"
			}
			plain := fmt.Sprintf("%s %s %s", fit(sb.Name, nameW), fit(sb.Agent, agentW), status)
			if i == m.cursor {
				row := " " + dot + " " + selStyle.Render(fit(plain, inner-3))
				if !focused {
					row = " " + dot + " " + lipgloss.NewStyle().Bold(true).Render(fit(plain, inner-3))
				}
				lines = append(lines, row)
				continue
			}
			lines = append(lines, " "+dot+" "+fit(sb.Name, nameW)+" "+mutedStyle.Render(fit(sb.Agent, agentW))+" "+st.Render(status))
		}
	}
	rendered := ts.Render(title)
	if m.listErr != nil && len(m.sandboxes) > 0 {
		// Keep showing the last good list, but make clear it may be stale.
		rendered += errStyle.Render(" ⚠ refresh failed")
	}
	return panel(rendered, strings.Join(lines, "\n"), w, h, focused)
}

func (m Model) viewDetail(w, h int) string {
	var tabs []string
	for t := tab(0); t < numTabs; t++ {
		if t == m.tab {
			tabs = append(tabs, tabActive.Render(t.String()))
		} else {
			tabs = append(tabs, tabInactive.Render(t.String()))
		}
	}
	title := strings.Join(tabs, mutedStyle.Render(" - "))
	if sb, ok := m.current(); ok && m.tab != tabDisk {
		title += mutedStyle.Render(" │ ") + titleNormal.Render(sb.Name)
	}
	content := m.detail.View()
	if m.detailKey == "" && m.tab != tabDisk {
		content = mutedStyle.Render(" select a sandbox")
	}
	if m.detail.TotalLineCount() > m.detail.Height {
		title += mutedStyle.Render(fmt.Sprintf(" %3.0f%%", m.detail.ScrollPercent()*100))
	}
	return panel(title, content, w, h, m.focus == focusDetail)
}

type binding struct{ key, desc string }

var footerKeys = []binding{
	{"enter", "attach"}, {"x", "shell"}, {"s", "start/stop"}, {"d", "remove"},
	{"n", "new"}, {"p", "port"}, {"[]", "tabs"}, {"/", "filter"}, {"?", "help"}, {"q", "quit"},
}

func (m Model) viewFooter() string {
	if m.filtering {
		return fit(" "+m.filter.View(), m.width)
	}
	var left string
	if len(m.busy) > 0 {
		left = " " + m.spinner.View() + " " + busyStyle.Render(m.status)
	} else if m.status != "" && time.Since(m.statusT) < 4*time.Second {
		left = " " + okStyle.Render(m.status)
	}
	var parts []string
	for _, b := range footerKeys {
		parts = append(parts, keyStyle.Render(b.key)+" "+mutedStyle.Render(b.desc))
	}
	hints := strings.Join(parts, mutedStyle.Render(" · "))
	if left != "" {
		avail := m.width - ansi.StringWidth(left) - 3
		if avail > 10 {
			return fit(left+"   "+ansi.Truncate(hints, avail, "…"), m.width)
		}
		return fit(left, m.width)
	}
	return fit(" "+hints, m.width)
}

var helpSections = []struct {
	title    string
	bindings []binding
}{
	{"Navigation", []binding{
		{"j/k ↑/↓", "move selection / scroll"},
		{"g/G", "jump to top / bottom"},
		{"h/l tab", "focus list / detail panel"},
		{"[ ] 1-4", "switch detail tab"},
		{"ctrl+d/u", "scroll detail panel"},
		{"/", "filter sandboxes (esc clears)"},
	}},
	{"Sandbox", []binding{
		{"enter a", "attach to agent (sbx run --name)"},
		{"x e", "open a shell (sbx exec -it)"},
		{"s", "start / stop"},
		{"d", "remove (with confirmation)"},
		{"p / P", "publish / unpublish a port"},
	}},
	{"Global", []binding{
		{"n", "create a new sandbox"},
		{"D", "remove all stopped sandboxes"},
		{"C", "toggle local / cloud sandboxes"},
		{"r", "refresh now"},
		{"?", "toggle this help"},
		{"q ctrl+c", "quit"},
	}},
}

func (m Model) viewHelp() string {
	var b strings.Builder
	for i, s := range helpSections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(headStyle.Render(s.title) + "\n")
		for _, bd := range s.bindings {
			b.WriteString("  " + keyStyle.Render(fit(bd.key, 10)) + " " + bd.desc + "\n")
		}
	}
	b.WriteString("\n" + mutedStyle.Render("press esc or ? to close"))
	return modalBox("Keybindings", b.String(), colAccent, 54)
}

func (m Model) viewForm() string {
	f := m.form
	w := min(64, m.width-6)
	var b strings.Builder
	for i, in := range f.inputs {
		ls := mutedStyle
		if i == f.idx {
			ls = labelStyle
		}
		in.Width = w - 8
		b.WriteString(ls.Render(f.labels[i]) + "\n" + in.View() + "\n\n")
	}
	b.WriteString(mutedStyle.Render("enter next/submit · tab switch field · esc cancel"))
	return modalBox(f.title, b.String(), colGreen, w)
}

func modalBox(title, body string, border lipgloss.Color, w int) string {
	content := lipgloss.NewStyle().Bold(true).Foreground(border).Render(title) + "\n\n" + body
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(0, 1).
		Width(w).
		Render(content)
}

// wrap hard-wraps text to w cells.
func wrap(s string, w int) string {
	if w <= 0 {
		return s
	}
	return ansi.Wrap(s, w, " ")
}
