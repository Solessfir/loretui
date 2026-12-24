package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// bracketedKey wraps a named (non-printable) key in angle brackets:
// "<space>", "<enter>" vs bare "c", "d", "D" for literal characters.
func bracketedKey(k string) string {
	switch k {
	case "space", "enter", "esc", "tab", "shift+tab":
		return "<" + k + ">"
	default:
		return k
	}
}

const helpHint = "Keybindings: ?"

// keybindBarFor returns the keybinding legend for the currently focused
// panel, pinned to the bottom of the screen - only the keys handleKey/
// handlePromptKey actually implement for that panel. The help hint comes last
// on every panel and truncateKeybindBar keeps it on a narrow terminal.
func keybindBarFor(focus focusPanel) string {
	switch focus {
	case focusFiles:
		return "Stage: " + bracketedKey("space") + " | Commit: c | Edit: e | Discard: d | Reset: D | Lock: L | " + helpHint
	case focusBranches:
		return "Checkout: " + bracketedKey("space") + " | New branch: n | Merge: M | Reset: g | " + helpHint
	case focusHistory:
		return "Checkout: " + bracketedKey("space") + " | Drop: d | Reset: g | " + helpHint
	default:
		return helpHint
	}
}

// Keep shortcuts whole, including when even the first entry cannot fit.
func truncateKeybindBar(bar string, width int) string {
	if width <= 0 {
		return ""
	}
	const sep = " | "
	const ellipsis = "…"
	if rest, ok := strings.CutSuffix(bar, sep+helpHint); ok && lipgloss.Width(bar) > width {
		if left := width - lipgloss.Width(sep+helpHint); left > 0 {
			return truncateKeybindBar(rest, left) + sep + helpHint
		}
		bar = helpHint
	}
	entries := strings.Split(bar, sep)
	var b strings.Builder
	length := 0
	for i, e := range entries {
		textLen := lipgloss.Width(e)
		prefix := ""
		if i > 0 {
			prefix = sep
		}
		if length+lipgloss.Width(prefix)+textLen > width {
			if length+lipgloss.Width(prefix+ellipsis) <= width {
				b.WriteString(prefix + ellipsis)
			}
			break
		}
		if i > 0 {
			b.WriteString(sep)
			length += lipgloss.Width(sep)
		}
		b.WriteString(e)
		length += textLen
	}
	return b.String()
}

var busyFrames = [...]string{"●∙∙", "∙●∙", "∙∙●", "∙●∙"}

func (m Model) footerText(width int, shortcuts string) string {
	if width <= 0 {
		return ""
	}
	left := ""
	if name := m.visibleActivityName(); name != "" {
		dots := busyFrames[m.activityFrame%len(busyFrames)]
		if width >= lipgloss.Width(dots)+2 {
			left = ansi.Truncate(name, width-lipgloss.Width(dots)-1, "…") + " " + dots
		} else {
			left = ansi.Truncate(dots, width, "")
		}
		left = fg(infoColor).Render(left)
	}
	remaining := width - lipgloss.Width(left)
	separator := ""
	if left != "" {
		separator = " | "
		remaining -= lipgloss.Width(separator)
	}
	right := truncateKeybindBar(shortcuts, remaining)
	if m.selectMode {
		right = lipgloss.NewStyle().Foreground(borderFocused).Render(
			ansi.Truncate("Select mode - highlight text in your terminal, then press any key to restore mouse", max(0, remaining), "…"))
	}
	if right == "" {
		return left
	}
	return left + separator + right
}

// renderPanel is retained for tests that assert on explicit size behavior.
// It still puts the title inside as content (legacy path). New code uses
// renderTitledPanel (see titles.go) so titles live in the top border line.
func renderPanel(focused bool, width, height int, title, content string) string {
	s := unfocusedPanelStyle
	if focused {
		s = focusedPanelStyle
	}
	return s.Width(width + borderWidth).Height(height + borderHeight).Render(title + "\n" + content)
}

// renderTitledPanelForStatus is a convenience for the compact status panel,
// jumpable/focusable via "1" (see keys.go), matching lazygit's real
// numbering (Gui.SidePanels' default order: Status, Files, Branches,
// Commits, Stash).
func renderTitledPanelForStatus(focused bool, width, height int, content string) string {
	return renderTitledPanel(focused, width, height, "1", "Status", content)
}

// aheadBehindArrows renders lazygit's exact ahead/behind indicator
// (pkg/gui/presentation/branches.go's BranchStatus): "↓N↑N" when the branch
// diverges both ways, "↓N" behind only, "↑N" ahead only, "" when in sync or
// no remote comparison is available (offline, no remote, not pushed yet).
func aheadBehindArrows(ahead, behind int) string {
	style := fg(editColor)
	switch {
	case behind > 0 && ahead > 0:
		return style.Render(fmt.Sprintf("↓%d↑%d", behind, ahead)) + " "
	case behind > 0:
		return style.Render(fmt.Sprintf("↓%d", behind)) + " "
	case ahead > 0:
		return style.Render(fmt.Sprintf("↑%d", ahead)) + " "
	default:
		return ""
	}
}

func (m Model) smallTerminalView() string {
	if m.height <= 0 {
		return ""
	}
	width := max(1, m.width-1)
	if m.visibleActivityName() != "" {
		footer := m.footerText(width, "q: quit | ctrl+c: quit")
		if m.height == 1 {
			return footer
		}
		return ansi.Truncate("Terminal too small. Resize to show panels.", width, "…") + "\n" + footer
	}
	if m.height == 1 {
		return ansi.Truncate("q:quit - resize terminal", width, "")
	}
	return ansi.Truncate("Terminal too small. Resize to show panels.", width, "…") +
		"\n" + ansi.Truncate("q / ctrl+c - quit", width, "…")
}

func listPositionCount(items list.Model) string {
	total := len(items.VisibleItems())
	current := 0
	if total > 0 {
		current = items.Index() + 1
	}
	return fmt.Sprintf("%d of %d", current, total)
}

// View keeps mouse reporting off in select mode so the terminal can select text.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	if !m.selectMode {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// statusText is the one-line summary in the Status panel, like lazygit's:
// "✓" only once the branch is known to match its remote.
func (m Model) statusText() string {
	text := aheadBehindArrows(m.status.AheadCount, m.status.BehindCount)
	if text == "" && m.status.HasRemoteInfo && m.status.Pushed {
		text = fg(fileStagedColor).Render("✓") + " "
	}
	return text + m.repoName + " → " + fg(fileStagedColor).Render(singleLineDisplay(m.status.Branch))
}

// renderListPanel renders one side panel with its scrollbar and position.
func (m Model) renderListPanel(panel focusPanel, items list.Model, delegate list.ItemDelegate, height, scrollOverride int, frame func(focused bool, content string) string) string {
	focused := m.paneFocused(panel)
	content := ""
	switch {
	case len(items.Items()) == 0:
	case items.SettingFilter():
		// The filter-input row lives inside list.Model's own View();
		// renderListWindow doesn't account for it (see its doc comment).
		content = strings.TrimLeft(items.View(), "\n\r")
	default:
		content = renderListWindow(items, delegate, height, scrollOverride)
	}
	box := frame(focused, content)
	if !items.SettingFilter() {
		total := len(items.VisibleItems())
		box = withScrollbar(box, effectiveScrollStart(scrollOverride, items.Index(), total, height), total, height, focused)
	}
	if len(items.Items()) > 0 {
		box = withBottomCount(box, listPositionCount(items), focused)
	}
	return box
}

func (m Model) renderFooter() string {
	footer := m.currentFooter()
	if footer == "" {
		return ""
	}
	lines := strings.Split(footer, "\n")
	if len(lines) > footerHeight {
		lines = lines[:footerHeight]
		lines[footerHeight-1] = ansi.Truncate(lines[footerHeight-1], max(0, m.width-2), "") + "…"
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width-1, "…")
	}
	return strings.Join(lines, "\n")
}

func (m Model) render() string {
	if m.width == 0 {
		return "loading..."
	}
	if !m.layoutFits() {
		return m.smallTerminalView()
	}
	m.syncPanelSizes()
	l := m.computeMouseLayout()

	titled := func(height int, num, title string) func(bool, string) string {
		return func(focused bool, content string) string {
			return renderTitledPanel(focused, m.panelWidth, height, num, title, content)
		}
	}
	var left []string
	if l.statusH > 0 {
		left = append(left, renderTitledPanelForStatus(m.paneFocused(focusStatus), m.panelWidth, statusPanelHeight-borderHeight, m.statusText()))
	}
	if l.filesH > 0 {
		left = append(left, m.renderListPanel(focusFiles, m.files, fileDelegate{focused: m.paneFocused(focusFiles)}, l.effFilesH, m.filesScrollOverride,
			titled(l.effFilesH, "2", "Files")))
	}
	if l.branchesH > 0 {
		left = append(left, m.renderListPanel(focusBranches, m.branches, m.titleDelegate(focusBranches), l.effBranchesH, m.branchesScrollOverride,
			func(focused bool, content string) string {
				return renderDualTitledPanel(focused, m.panelWidth, l.effBranchesH, "3", "Local branches", "Remotes", !m.showRemoteBranches, content)
			}))
	}
	if l.historyH > 0 {
		left = append(left, m.renderListPanel(focusHistory, m.history, m.titleDelegate(focusHistory), l.effHistoryH, m.historyScrollOverride,
			titled(l.effHistoryH, "4", "History")))
	}

	var right []string
	if l.diffH > 0 {
		focused := m.paneFocused(focusDiff)
		box := renderTitledPanel(focused, m.diff.vp.Width(), l.effDiffH, "0", m.mainPanelTitle(), m.diff.vp.View())
		right = append(right, withScrollbar(box, m.diff.vp.YOffset(), m.diff.totalLines, l.effDiffH, focused))
	}
	if l.logH > 0 {
		height := max(0, l.logH-borderHeight)
		right = append(right, renderTitledPanel(m.paneFocused(focusCommandLog), m.diff.vp.Width(), height, "6", "Command Log", m.log.LastLines(height)))
	}

	var columns []string
	for _, column := range [][]string{left, right} {
		if len(column) > 0 {
			columns = append(columns, lipgloss.JoinVertical(lipgloss.Left, column...))
		}
	}
	rows := []string{lipgloss.JoinHorizontal(lipgloss.Top, columns...)}
	if footer := m.renderFooter(); footer != "" {
		rows = append(rows, footer)
	}
	rows = append(rows, keybindBarStyle.Render(m.footerText(m.width-1, m.shortcuts())))
	full := lipgloss.JoinVertical(lipgloss.Left, rows...)

	if modal := m.renderOpenModal(); modal != "" {
		return overlayCenter(modal, full, m.width, m.height)
	}
	return full
}

// shortcuts is the legend for whatever currently takes keys.
func (m Model) shortcuts() string {
	switch {
	case m.showHelp && m.helpInput.Focused():
		return "Execute: <enter> | Clear filter: <esc>"
	case m.showHelp || m.prompt == promptDiscardMenu:
		return "Execute: <enter> | Close/Cancel: <esc>"
	case m.prompt == promptCommit && m.bodyFocused:
		return "Commit: <ctrl+s> | Summary: <tab> | Close/Cancel: <esc>"
	case m.prompt == promptCommit:
		return "Commit: <enter> | Description: <tab> | Close/Cancel: <esc>"
	case m.prompt != promptNone:
		return "Confirm: <enter> | Close/Cancel: <esc>"
	}
	return keybindBarFor(m.focus)
}

// renderOpenModal renders the popup covering the panels, or "".
func (m Model) renderOpenModal() string {
	if m.showHelp {
		return m.renderHelpModal()
	}
	if m.prompt != promptNone {
		return m.renderPromptModal()
	}
	return ""
}

func (m Model) modalSize() (width, height int) {
	modal := m.renderOpenModal()
	if modal == "" {
		return 0, 0
	}
	return lipgloss.Width(modal), lipgloss.Height(modal)
}
