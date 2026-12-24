package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/solessfir/loretui/internal/lore"
)

const (
	lockGlyph = "\uebe7" // cod-lock_small, whose base sits on the text baseline
	// Kitty enlarges an icon to two cells when a plain space follows it. A
	// no-break space keeps every lock small, whatever comes after it.
	iconGap           = "\u00a0"
	maxLockOwnerWidth = 12
	minLockedName     = 8 // cells of a file name kept before its lock gives way
)

// lockOwnerName is empty when the server has no accounts to name.
func lockOwnerName(owner string) string {
	if owner == lore.AnonymousOwner {
		return ""
	}
	return singleLineDisplay(owner)
}

// lockBadge marks a file with an active lore file lock, naming the owner when
// it is someone else.
func (i fileItem) lockBadge() string {
	owner := ""
	if !i.lockedByMe {
		owner = ansi.Truncate(lockOwnerName(i.lockOwner), maxLockOwnerWidth, "…")
	}
	switch {
	case showIcons && owner != "":
		return lockGlyph + iconGap + owner
	case showIcons:
		return lockGlyph + iconGap
	case owner != "":
		return "locked by " + owner
	}
	return "locked"
}

// truncateBeforeLock shortens the name rather than losing the lock at the edge.
func (i fileItem) truncateBeforeLock(label string, rowWidth int) string {
	if !i.locked {
		return label
	}
	icon := iconSegment(iconForFile(i.path), lipgloss.NewStyle())
	used := 2*i.depth + 2 + ansi.StringWidth(icon) + 1 + ansi.StringWidth(i.lockBadge())
	return ansi.Truncate(label, max(minLockedName, rowWidth-used), "…")
}

// lockBadgeStyle colors the badge by ownership: green for a lock you
// hold yourself, yellow for someone else's (the case that actually blocks you).
func lockBadgeStyle(lockedByMe bool) lipgloss.Style {
	if lockedByMe {
		return fg(fileStagedColor)
	}
	return fg(editColor)
}

// scrollMargin is how many rows of context past the cursor scrollWindowStart
// tries to keep visible ("scrolloff") - a couple of upcoming rows show
// before the window scrolls, rather than the cursor sitting on the last
// visible row.
const scrollMargin = 2

// scrollWindowStart returns the first visible index for a continuous
// scroll window of size height around cursor, clamped to [0, total-height].
// Shared by renderListWindow and rowClickTarget so rendering and click
// hit-testing can never disagree about what's on screen.
func scrollWindowStart(cursor, total, height int) int {
	if height <= 0 || total <= height {
		return 0
	}
	// A short panel has no room for the full margin above the cursor.
	margin := min(scrollMargin, (height-1)/2)
	start := 0
	if cursor+margin >= height {
		start = cursor + margin - height + 1
	}
	if start > total-height {
		start = total - height
	}
	if start < 0 {
		start = 0
	}
	return start
}

// effectiveScrollStart resolves the window's actual top row: override when
// set (>= 0, meaning mouse-wheel scrolling has panned the view away from
// the cursor) and still valid for the current item count, otherwise the
// cursor-follow window (scrollWindowStart).
func effectiveScrollStart(override, cursor, total, height int) int {
	if height <= 0 || total <= height {
		return 0
	}
	if override >= 0 && override <= total-height {
		return override
	}
	return scrollWindowStart(cursor, total, height)
}

// renderListWindow renders m's visible items through delegate in a
// continuous scroll window (see effectiveScrollStart) instead of calling
// list.Model's own paginated View(). Only valid while m isn't actively
// showing its filter-input row - callers fall back to m.View() while
// typing a filter (see view.go).
func renderListWindow(m list.Model, delegate list.ItemDelegate, height, scrollOverride int) string {
	items := m.VisibleItems()
	if len(items) == 0 || height <= 0 {
		return ""
	}
	start := effectiveScrollStart(scrollOverride, m.Index(), len(items), height)
	end := min(len(items), start+height)

	var b strings.Builder
	for i := start; i < end; i++ {
		delegate.Render(&b, m, i, items[i])
		if i != end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func fileStatusColor(staged bool) color.Color {
	if staged {
		return fileStagedColor
	}
	return fileUnstagedColor
}

func fileNameStyle(staged bool) lipgloss.Style {
	if staged {
		return lipgloss.NewStyle().Foreground(fileStagedColor)
	}
	return lipgloss.NewStyle()
}

// fileItem is one row in the Files panel: either a directory node (isDir,
// toggled open/closed with Enter/Space) or a file leaf carrying the
// FileChange it represents. Rebuilt fresh from Status on every refresh by
// statusToItems; collapse state is carried separately on Model so it
// survives a refresh. label is the row's display text (see rowLabel).
type fileItem struct {
	path          string
	label         string
	isDir         bool
	trackedChange bool
	depth         int
	change        lore.FileChange
	staged        bool
	allStaged     bool // only meaningful when isDir - see fileTreeNode.allStaged
	collapsed     bool // only meaningful when isDir
	locked        bool // only meaningful for files; lore lock held by anyone
	lockedByMe    bool // only meaningful when locked is true
	lockOwner     string
}

func (i fileItem) FilterValue() string { return i.path }

// fileDelegate renders Files list items itself, rather than going through
// list.DefaultDelegate's Title()/Description() two-line convention - lore's
// per-file status is conveyed by color (see fileStatusColor/fileNameStyle),
// not a text label, and each row (file or directory) is a single line.
type fileDelegate struct {
	focused bool
}

func (d fileDelegate) Height() int                         { return 1 }
func (d fileDelegate) Spacing() int                        { return 0 }
func (d fileDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

// Cursor emphasis preserves semantic foreground colors. Only the focused
// panel adds a background, bounded to the panel's content width.
func cursorRowStyle(focused bool, width int) lipgloss.Style {
	style := lipgloss.NewStyle().Bold(true).Width(width)
	if focused {
		style = style.Background(selectedBg)
	}
	return style
}

func selectedRowStyle(width int) lipgloss.Style {
	return cursorRowStyle(true, width)
}

func renderStyledRow(style lipgloss.Style, display string) string {
	// Lipgloss's automatic width padding carries background but drops bold.
	if padding := style.GetWidth() - lipgloss.Width(display); padding > 0 {
		display += style.UnsetWidth().UnsetMaxWidth().Render(strings.Repeat(" ", padding))
	}
	return style.Render(display)
}

func singleLineDisplay(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return '\ufffd'
		}
		return char
	}, text)
}

func (d fileDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	fi, ok := listItem.(fileItem)
	if !ok {
		return
	}
	indent := strings.Repeat("  ", fi.depth)
	label := fi.truncateBeforeLock(singleLineDisplay(fi.label), m.Width())
	selected := index == m.Index()

	if !selected {
		// ANSI-aware clip to the panel's own content width - a deeply
		// indented or long-labeled row would otherwise overflow past the
		// Files panel's right border into the panel beside it.
		clip := lipgloss.NewStyle().MaxWidth(m.Width())
		if fi.isDir {
			arrow := "▼"
			if fi.collapsed {
				arrow = "▶"
			}
			style := fileNameStyle(fi.allStaged)
			display := style.Render(indent+arrow+" ") + iconSegment(iconForDir(!fi.collapsed), lipgloss.NewStyle()) + style.Render(label)
			fmt.Fprint(w, clip.Render(ansi.Truncate(display, m.Width(), "…")))
			return
		}
		// File, not selected: apply per-part colors (status red/green, name color for staged)
		statusStyle := lipgloss.NewStyle().Foreground(fileStatusColor(fi.staged))
		nameStyle := fileNameStyle(fi.staged)
		line := indent + statusStyle.Render(string(fi.change.Status)) + " " + iconSegment(iconForFile(fi.path), lipgloss.NewStyle()) + nameStyle.Render(label)
		if fi.locked {
			line += " " + lockBadgeStyle(fi.lockedByMe).Render(fi.lockBadge())
		}
		fmt.Fprint(w, clip.Render(ansi.Truncate(line, m.Width(), "…")))
		return
	}

	rowWidth := m.Width()
	rowStyle := cursorRowStyle(d.focused, rowWidth)
	if !d.focused {
		rowStyle = rowStyle.UnsetWidth()
	}
	// Inner renders reset attributes, so each segment carries cursor styling.
	segmentStyle := rowStyle.UnsetWidth()

	if fi.isDir {
		arrow := "▼"
		if fi.collapsed {
			arrow = "▶"
		}
		style := rowStyle
		if fi.allStaged {
			style = style.Foreground(fileStagedColor)
		}
		dirSegment := style.UnsetWidth()
		display := dirSegment.Render(indent+arrow+" ") + iconSegment(iconForDir(!fi.collapsed), segmentStyle) + dirSegment.Render(label)
		fmt.Fprint(w, renderStyledRow(style, ansi.Truncate(display, rowWidth, "…")))
		return
	}

	// Selected file
	statColor := fileStatusColor(fi.staged)
	statStyle := segmentStyle.Foreground(statColor)

	nameStyle := segmentStyle.Inherit(fileNameStyle(fi.staged))

	// The separator space must also carry the background, otherwise you get
	// "A{no-bg space}Filename" under selection.
	selSpace := segmentStyle

	colored := selSpace.Render(indent) +
		statStyle.Render(string(fi.change.Status)) +
		selSpace.Render(" ") +
		iconSegment(iconForFile(fi.path), segmentStyle) +
		nameStyle.Render(label)
	if fi.locked {
		colored += selSpace.Render(" ") + segmentStyle.Inherit(lockBadgeStyle(fi.lockedByMe)).Render(fi.lockBadge())
	}

	fmt.Fprint(w, renderStyledRow(rowStyle, ansi.Truncate(colored, rowWidth, "…")))
}

// statusToItems flattens a Status's changed files into a directory tree
// (see filetree.go), respecting which directories are currently collapsed.
// locks maps path -> held lock (see loadLocksCmd); nil is fine (no badges).
// currentUserID (see lore.CurrentUserID) decides lockedByMe; "" (not yet
// loaded, or unauthenticated) just means every lock shows as someone
// else's rather than guessing.
func statusToItems(s lore.Status, collapsedDirs map[string]bool, locks map[string]lore.Lock, currentUserID string) []list.Item {
	tree := buildFileTree(s)
	rows := flattenFileTree(tree, collapsedDirs)

	items := make([]list.Item, 0, len(rows))
	for _, row := range rows {
		lock, locked := locks[row.node.path]
		lockedByMe := locked && currentUserID != "" && lock.Owner == currentUserID
		items = append(items, fileItem{
			path:          row.node.path,
			label:         row.label,
			isDir:         row.node.isDir,
			trackedChange: row.node.hasChange,
			depth:         row.depth,
			change:        row.node.change,
			staged:        row.node.staged,
			allStaged:     row.node.allStaged,
			collapsed:     collapsedDirs[row.node.path],
			locked:        locked,
			lockedByMe:    lockedByMe,
			lockOwner:     lock.Holder(),
		})
	}
	return items
}

type branchItem struct {
	branch lore.Branch
}

func (i branchItem) Title() string {
	// Structural title for filtering / list model. Visual rendering
	// (recency, colors, * / ✓ ) happens in compactTitleDelegate.
	return i.branch.Name
}

func (i branchItem) Description() string { return "" }

func (i branchItem) FilterValue() string { return i.branch.Name }

func branchesToItems(branches []lore.Branch) []list.Item {
	// Lore lists branches in no particular order, which would shuffle them on
	// every refresh. Like lazygit: the current branch, then the newest.
	branches = slices.Clone(branches)
	slices.SortStableFunc(branches, func(a, b lore.Branch) int {
		if a.Current != b.Current {
			if a.Current {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Created, a.Created), cmp.Compare(a.Name, b.Name))
	})
	items := make([]list.Item, 0, len(branches))
	for _, b := range branches {
		items = append(items, branchItem{branch: b})
	}
	return items
}

// branchRecency returns a short recency string like "3d" or "  " for display,
// matching lazygit style. "3d" here represents age of the branch tip.
func branchRecency(b lore.Branch) string {
	if b.Current {
		return "*"
	}
	if b.Created == 0 {
		return "  "
	}
	// created is always epoch milliseconds (verified against lore's own
	// formatting: lore-client/src/cli/commands/branch.rs uses
	// DateTime::from_timestamp_millis on this same field).
	t := time.UnixMilli(b.Created)
	age := time.Since(t)
	if age < 0 {
		age = 0
	}
	if d := int(age.Hours() / 24); d > 0 {
		if d < 10 {
			return fmt.Sprintf(" %dd", d)
		}
		return fmt.Sprintf("%dd", d)
	}
	if h := int(age.Hours()); h > 0 {
		return fmt.Sprintf("%2dh", h)
	}
	return fmt.Sprintf("%2dm", int(age.Minutes()))
}

// shortHash truncates a revision hash to the compact form shown in the
// History panel and used in confirm prompts/command-log labels.
func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}

// revertCommitMessage builds the auto-commit message lore.RevertRevision
// passes via --message for a Drop (see keys.go's "d" on focusHistory),
// matching git revert's own default of naming what was undone rather than
// leaving the new revision's message blank. Empty when the reverted
// revision itself had no message to quote.
func revertCommitMessage(original string) string {
	if original == "" {
		return ""
	}
	return `Revert "` + original + `"`
}

// formatBranchLog renders a branch's revision list as plain colored text
// for the main panel's "Log" view (Branches focused) - one line per
// revision, matching the History panel's own hash/author/message styling.
func formatBranchLog(revisions []lore.Revision) string {
	if len(revisions) == 0 {
		return "No revisions."
	}
	green := fg(fileStagedColor)
	lines := make([]string, 0, len(revisions))
	for _, rv := range revisions {
		author := authorName(rv.Author)
		subject, _, _ := strings.Cut(rv.Message, "\n")
		lines = append(lines, green.Render(shortHash(rv.Hash))+" "+fg(authorColor(author)).Render(author)+" "+singleLineDisplay(subject))
	}
	return strings.Join(lines, "\n")
}

type revisionItem struct {
	revision lore.Revision
	unpushed bool // true when this revision hasn't reached the remote branch yet
}

func (i revisionItem) Title() string {
	// structural
	if i.revision.Hash != "" {
		return fmt.Sprintf("%s %s", i.revision.Hash, i.revision.Message)
	}
	return fmt.Sprintf("%d  %s", i.revision.Number, i.revision.Message)
}

func (i revisionItem) Description() string { return "" }

func (i revisionItem) FilterValue() string { return i.revision.Message }

// historyToItems builds the History panel's rows, marking each revision
// unpushed when it's newer than the remote branch's latest known revision.
// When hasRemoteInfo is false (offline, unauthorized), nothing is marked
// unpushed rather than guessing.
func historyToItems(revisions []lore.Revision, remoteRevisionNumber uint64, hasRemoteInfo bool) []list.Item {
	items := make([]list.Item, 0, len(revisions))
	for _, rv := range revisions {
		unpushed := hasRemoteInfo && uint64(rv.Number) > remoteRevisionNumber
		items = append(items, revisionItem{revision: rv, unpushed: unpushed})
	}
	return items
}

// compactTitleDelegate is a minimal ItemDelegate for single-line branch/history
// lists. It renders only the Title() on one row (Description is ignored/empty).
// Selection highlight is a full-width background only on the focused panel,
// matching the fileDelegate and lazygit's focused vs inactive selection.
type compactTitleDelegate struct {
	focused     bool
	width       int // content width for bounding the bg highlight
	authorWidth int // History's author column when it shows full names
}

func (d compactTitleDelegate) Height() int                         { return 1 }
func (d compactTitleDelegate) Spacing() int                        { return 0 }
func (d compactTitleDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d compactTitleDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	selected := index == m.Index()

	// Breathing room inside the panel (1 col right gutter for text).
	contentW := d.width
	if contentW > 1 {
		contentW--
	}
	rowStyle := lipgloss.NewStyle().Width(contentW).MaxWidth(contentW)
	if selected {
		rowStyle = cursorRowStyle(d.focused, contentW).MaxWidth(contentW)
		if d.focused {
			rowStyle = rowStyle.Width(d.width).MaxWidth(d.width)
		}
	}
	segmentStyle := rowStyle.UnsetWidth().UnsetMaxWidth()

	// Branch rows: current branch shows "* name" in green; others show a
	// cyan recency prefix ("3d"). Title split (Local/Remotes) handled at
	// panel title level.
	if bi, ok := listItem.(branchItem); ok {
		name := singleLineDisplay(bi.branch.Name)

		green := segmentStyle.Foreground(fileStagedColor).Bold(true)
		cyan := segmentStyle.Foreground(infoColor)

		var display string
		if bi.branch.Current {
			display = green.Render("* ") + segmentStyle.Render(name)
		} else {
			rec := branchRecency(bi.branch)
			display = cyan.Render(rec+" ") + segmentStyle.Render(name)
		}

		fmt.Fprint(w, renderStyledRow(rowStyle, ansi.Truncate(display, contentW, "…")))
		return
	}

	// Special for history/revision to match lazygit's own unpushed/pushed
	// hash coloring (pkg/gui/presentation/commits.go's getHashColor: red
	// StatusUnpushed vs green StatusPushed/StatusMerged - lore only has the
	// two-state distinction, no separate "merged upstream" status) |
	// author ○ | message.
	if ri, ok := listItem.(revisionItem); ok {
		hash := ri.revision.Hash
		if hash == "" {
			hash = fmt.Sprintf("%d", ri.revision.Number)
		} else {
			hash = shortHash(hash)
		}
		name := authorName(ri.revision.Author)
		date, author := "", shortAuthor(name)
		// Wide panes (half or full screen) have room for the date and full name.
		if d.width >= wideHistoryWidth {
			if ri.revision.Created > 0 {
				date = time.UnixMilli(ri.revision.Created).Format("02 Jan 2006") + " "
			}
			author = padRight(ansi.Truncate(name, max(2, d.authorWidth), "…"), d.authorWidth)
		}
		msg, _, _ := strings.Cut(ri.revision.Message, "\n")
		msg = singleLineDisplay(msg)

		hashColor := fileStagedColor // green
		if ri.unpushed {
			hashColor = fileUnstagedColor // red
		}
		hashStyle := segmentStyle.Foreground(hashColor)
		authorStyle := segmentStyle.Foreground(authorColor(name))

		// Spaces and messages need the same attributes as colored segments.
		display := hashStyle.Render(hash) +
			segmentStyle.Render(" "+date) +
			authorStyle.Render(author+" ○") +
			segmentStyle.Render(" ") +
			segmentStyle.Render(msg)

		fmt.Fprint(w, renderStyledRow(rowStyle, ansi.Truncate(display, contentW, "…")))
		return
	}

	// Generic (other): use Title()
	title := ""
	if it, ok := listItem.(interface{ Title() string }); ok {
		title = singleLineDisplay(it.Title())
	}
	fmt.Fprint(w, renderStyledRow(rowStyle, ansi.Truncate(title, contentW, "…")))
}
