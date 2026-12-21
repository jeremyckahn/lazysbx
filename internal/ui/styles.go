package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	colAccent  = lipgloss.Color("#5FAFFF")
	colGreen   = lipgloss.Color("#87D75F")
	colRed     = lipgloss.Color("#FF5F5F")
	colYellow  = lipgloss.Color("#FFD75F")
	colMuted   = lipgloss.Color("#808080")
	colBorder  = lipgloss.Color("#585858")
	colSelBg   = lipgloss.Color("#264F78")
	colTitleFg = lipgloss.Color("#FFFFFF")

	focusBorder  = lipgloss.NewStyle().Foreground(colGreen).Bold(true)
	normalBorder = lipgloss.NewStyle().Foreground(colBorder)
	titleActive  = lipgloss.NewStyle().Foreground(colGreen).Bold(true)
	titleNormal  = lipgloss.NewStyle().Foreground(colTitleFg)
	tabActive    = lipgloss.NewStyle().Foreground(colGreen).Bold(true).Underline(true)
	tabInactive  = lipgloss.NewStyle().Foreground(colMuted)

	runningStyle = lipgloss.NewStyle().Foreground(colGreen)
	stoppedStyle = lipgloss.NewStyle().Foreground(colMuted)
	otherStyle   = lipgloss.NewStyle().Foreground(colYellow)
	selStyle     = lipgloss.NewStyle().Background(colSelBg).Foreground(colTitleFg).Bold(true)
	mutedStyle   = lipgloss.NewStyle().Foreground(colMuted)
	keyStyle     = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	labelStyle   = lipgloss.NewStyle().Foreground(colAccent)
	errStyle     = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	okStyle      = lipgloss.NewStyle().Foreground(colGreen)
	busyStyle    = lipgloss.NewStyle().Foreground(colYellow)
	headStyle    = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
)

// panel draws a lazygit-style box with the title embedded in the top border.
// w and h are the outer dimensions.
func panel(title, content string, w, h int, focused bool) string {
	if w < 4 || h < 2 {
		return ""
	}
	bs := normalBorder
	if focused {
		bs = focusBorder
	}
	inner := w - 2

	t := ansi.Truncate(title, inner-2, "…")
	tw := ansi.StringWidth(t)
	top := bs.Render("╭─") + t + bs.Render(strings.Repeat("─", max(0, inner-1-tw))+"╮")

	lines := strings.Split(content, "\n")
	body := make([]string, 0, h-2)
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		body = append(body, bs.Render("│")+fit(l, inner)+bs.Render("│"))
	}
	bottom := bs.Render("╰" + strings.Repeat("─", inner) + "╯")
	return top + "\n" + strings.Join(body, "\n") + "\n" + bottom
}

// fit truncates or pads s to exactly w display cells.
func fit(s string, w int) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	if ansi.StringWidth(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

// overlay draws fg centered on top of bg.
func overlay(bg, fg string, width, height int) string {
	bgLines := strings.Split(bg, "\n")
	for len(bgLines) < height {
		bgLines = append(bgLines, "")
	}
	fgLines := strings.Split(fg, "\n")
	fw := 0
	for _, l := range fgLines {
		fw = max(fw, ansi.StringWidth(l))
	}
	x := max(0, (width-fw)/2)
	y := max(0, (height-len(fgLines))/2)
	for i, l := range fgLines {
		row := y + i
		if row >= len(bgLines) {
			break
		}
		b := fit(bgLines[row], width)
		left := ansi.Truncate(b, x, "")
		right := ansi.TruncateLeft(b, x+ansi.StringWidth(l), "")
		bgLines[row] = left + "\x1b[0m" + l + "\x1b[0m" + right
	}
	return strings.Join(bgLines, "\n")
}
