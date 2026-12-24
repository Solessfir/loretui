package ui

import (
	"strings"

	"charm.land/bubbles/v2/list"
)

// Screen modes, cycled with + and _ like lazygit: the focused side panel gets
// a third of the width, half of it, or the whole screen.
const (
	screenNormal = iota
	screenHalf
	screenFull
	screenModeCount
)

// footerHeight is the most rows an error above the keybinding bar may take.
const footerHeight = 3

// keybindBarHeight is the single always-visible row at the very bottom of
// the screen showing the keybinding legend.
const keybindBarHeight = 1

// statusPanelHeight is the outer height (incl. borders) of the status panel.
const statusPanelHeight = 3

// borderWidth/borderHeight are the space every bordered panel's rounded
// border consumes.
const (
	borderWidth  = 2
	borderHeight = 2
)

const minPanelHeight = 1 + borderHeight

// commandLogPanelHeight is the outer height of the command log on terminals
// tall enough for it.
const commandLogPanelHeight = 10

// mouseLayout is where every panel sits this frame, shared by rendering and
// mouse hit testing so they can never disagree. A panel that is not on screen
// has no height (side panels) or its column has no width.
type mouseLayout struct {
	effFilesH, effBranchesH, effHistoryH, effDiffH int
	leftW, rightW                                  int
	statusH, filesH, branchesH, historyH           int
	diffH, logH                                    int
	mainH                                          int
	filesBoxTop, branchesBoxTop, historyBoxTop     int
	diffBoxLeft, diffBoxTop, diffAreaEnd           int
}

func isSidePanel(panel focusPanel) bool {
	return panel == focusFiles || panel == focusBranches || panel == focusHistory
}

func (m Model) commandLogHeight() int {
	switch {
	case m.hideLog:
		return 0
	case m.height < 40:
		return minPanelHeight
	}
	return commandLogPanelHeight
}

func (m Model) computeMouseLayout() mouseLayout {
	bottom := keybindBarHeight
	if footer := m.currentFooter(); footer != "" {
		bottom += min(footerHeight, strings.Count(footer, "\n")+1)
	}
	var l mouseLayout
	l.mainH = max(0, m.height-bottom)

	// Reserve 1 column of slack instead of filling the terminal to its exact
	// last column - at an exact fit, a glyph rendering one column wider than
	// lipgloss counts it cascades a visual shift through every panel below it.
	usable := max(0, m.width-1)
	switch {
	case m.screenMode == screenFull && isSidePanel(m.focus):
		l.leftW = usable
	case m.screenMode == screenFull:
		l.rightW = usable
	case m.screenMode == screenHalf && isSidePanel(m.focus):
		l.leftW = usable / 2
		l.rightW = usable - l.leftW
	default:
		widths := distributeSpace([]layoutBox{{Weight: 1}, {Weight: 2}}, usable)
		l.leftW, l.rightW = widths[0], widths[1]
	}

	switch {
	case l.leftW == 0:
	case l.rightW == 0:
		switch m.focus {
		case focusFiles:
			l.filesH = l.mainH
		case focusBranches:
			l.branchesH = l.mainH
		default:
			l.historyH = l.mainH
		}
	default:
		l.statusH = statusPanelHeight
		l.filesH, l.branchesH, l.historyH = m.sideHeights(l.mainH - statusPanelHeight)
	}

	// Focusing the command log expands it over the main panel, like lazygit.
	switch {
	case l.rightW == 0:
	case m.focus == focusCommandLog:
		l.logH = l.mainH
	case m.screenMode == screenFull:
		l.diffH = l.mainH
	default:
		l.logH = m.commandLogHeight()
		l.diffH = max(0, l.mainH-l.logH)
	}

	l.effFilesH = max(0, l.filesH-borderHeight)
	l.effBranchesH = max(0, l.branchesH-borderHeight)
	l.effHistoryH = max(0, l.historyH-borderHeight)
	l.effDiffH = max(0, l.diffH-borderHeight)
	l.filesBoxTop = l.statusH
	l.branchesBoxTop = l.filesBoxTop + l.filesH
	l.historyBoxTop = l.branchesBoxTop + l.branchesH
	l.diffBoxLeft = l.leftW
	l.diffAreaEnd = l.diffBoxTop + l.diffH
	return l
}

// sideHeights sizes the side panels to their content, like lazygit: unfocused
// panels take what they need up to a share of the column, the focused one may
// grow to fit its content, and spare rows go to whichever still has more to show.
func (m Model) sideHeights(avail int) (files, branches, history int) {
	lists := [3]list.Model{m.files, m.branches, m.history}
	panels := [3]focusPanel{focusFiles, focusBranches, focusHistory}
	share := max(minPanelHeight, avail/4)
	var want, h [3]int
	focused, used := -1, 0
	for i, items := range lists {
		// All items, not only filtered ones, so panels keep still while filtering.
		rows := len(items.Items())
		if items.SettingFilter() {
			rows += 2 // the filter input and the gap below it
		}
		want[i] = max(minPanelHeight, rows+borderHeight)
		if m.focus == panels[i] {
			focused = i
			continue
		}
		h[i] = min(want[i], share)
		used += h[i]
	}
	if focused >= 0 {
		h[focused] = max(minPanelHeight, min(want[focused], avail-used))
		used += h[focused]
	}
	for _, i := range []int{1, 2, 0} { // short terminal: give up unfocused rows first
		for used > avail && i != focused && h[i] > minPanelHeight {
			h[i]--
			used--
		}
	}
	for _, i := range []int{0, 2, 1} {
		if grow := min(avail-used, want[i]-h[i]); grow > 0 {
			h[i] += grow
			used += grow
		}
	}
	h[2] += max(0, avail-used)
	return h[0], h[1], h[2]
}

// syncPanelSizes propagates the current layout to every sub-widget.
func (m *Model) syncPanelSizes() {
	if m.width == 0 {
		return
	}
	l := m.computeMouseLayout()
	if l.leftW > 0 {
		m.panelWidth = max(0, l.leftW-borderWidth)
	}
	for _, panel := range []struct {
		items  *list.Model
		height int
	}{
		{items: &m.files, height: l.effFilesH},
		{items: &m.branches, height: l.effBranchesH},
		{items: &m.history, height: l.effHistoryH},
	} {
		// A refresh empties a filtered list until its new matches arrive. Resizing
		// it then would move the selection to the top.
		if panel.items.Index() > 0 && len(panel.items.VisibleItems()) == 0 {
			continue
		}
		panel.items.SetShowFilter(panel.items.SettingFilter())
		panel.items.SetSize(m.panelWidth, panel.height)
	}
	if l.rightW > 0 {
		if width := max(0, l.rightW-borderWidth); width != m.diff.vp.Width() {
			m.diff.vp.SetWidth(width)
		}
		// Keep the scroll position while the command log covers the main panel.
		if l.diffH > 0 {
			m.diff.vp.SetHeight(l.effDiffH)
			m.diff.vp.SetYOffset(m.diff.vp.YOffset())
		}
	}
}

func (m Model) layoutFits() bool {
	l := m.computeMouseLayout()
	if l.leftW == 0 && l.rightW == 0 {
		return false
	}
	if l.leftW > 0 {
		if l.leftW <= borderWidth || l.statusH+l.filesH+l.branchesH+l.historyH > l.mainH ||
			max(l.effFilesH, l.effBranchesH, l.effHistoryH) < 1 {
			return false
		}
	}
	if l.rightW > 0 {
		if l.rightW <= borderWidth || l.diffH+l.logH > l.mainH || l.logH == 0 && l.effDiffH < 1 ||
			l.logH > 0 && l.logH < minPanelHeight ||
			m.focus != focusCommandLog && l.effDiffH < 1 {
			return false
		}
	}
	modalWidth, modalHeight := m.modalSize()
	return modalWidth <= m.width && modalHeight <= m.height
}

// setFocus moves focus to panel, which can change the layout.
func (m *Model) setFocus(panel focusPanel) {
	m.focus = panel
	m.syncPanelSizes()
	m.syncFocusDelegates()
}
