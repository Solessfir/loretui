package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestColorizeDiff_MatchesGitRolesAndKeepsHunkContextDefault(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	input := "diff --git a/a.txt b/a.txt\nindex 123..456\n--- a.txt\n+++ a.txt\n@@ -1 +1 @@ function name\n context\n-old\n+new"
	want := "\x1b[1mdiff --git a/a.txt b/a.txt\x1b[0m\n\x1b[1mindex 123..456\x1b[0m\n\x1b[1m--- a.txt\x1b[0m\n\x1b[1m+++ a.txt\x1b[0m\n\x1b[36m@@ -1 +1 @@\x1b[0m function name\n context\n\x1b[31m-old\x1b[0m\n\x1b[32m+new\x1b[0m"
	if got := colorizeDiff(input); got != want {
		t.Fatalf("diff attributes = %q, want %q", got, want)
	}
}

func TestColorizeDiff_PreservesLineContent(t *testing.T) {
	input := "hello.txt\n--- hello.txt@1\n+++ hello.txt\n@@ -1 +1,2 @@\n Hello, Lore\n+Second line added\n"
	out := colorizeDiff(input)
	for _, want := range []string{"hello.txt", "--- hello.txt@1", "+++ hello.txt", "@@ -1 +1,2 @@", "Hello, Lore", "Second line added"} {
		if !containsSubstring(out, want) {
			t.Fatalf("colorizeDiff output missing %q; got %q", want, out)
		}
	}
}

func containsSubstring(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func TestDiffModel_LeftRightKeysDoNotHorizontallyScroll(t *testing.T) {
	// The diff pane never wraps or scrolls horizontally (lazygit clips
	// instead) - left/right must be inert here so loretui's own h/l
	// panel-switch shortcuts (and stray arrow presses) can never leave a
	// nonzero scroll offset that silently clips the next file's diff.
	m := newDiffModel(80, 24)
	if m.vp.KeyMap.Left.Enabled() || m.vp.KeyMap.Right.Enabled() {
		t.Fatal("expected viewport's Left/Right keybindings to be disabled")
	}
}

func TestNewDiffModel_SetContentDoesNotPanic(t *testing.T) {
	m := newDiffModel(80, 24)
	m.SetContent("some diff text\n")
}

func TestDiffModel_BorderScrollbarKeepsColoredLongLinesWithinPanel(t *testing.T) {
	// Truncation must be ANSI-aware - a raw rune-count slice through the
	// middle of an escape code corrupts the terminal's color state for
	// every row rendered after it.
	m := newDiffModel(20, 5)
	m.vp.Width = 20
	// More lines than the viewport height exercises the scrollbar path.
	var lines []string
	for i := 0; i < 10; i++ {
		lines = append(lines, "+"+strings.Repeat("x", 100))
	}
	m.SetContent(strings.Join(lines, "\n"))

	out := renderTitledPanel(true, m.vp.Width, m.vp.Height, "5", "Patch", m.vp.View())
	out = withScrollbar(out, m.vp.YOffset, m.totalLines, m.vp.Height, true)
	for i, line := range strings.Split(out, "\n") {
		w := lipgloss.Width(line)
		if w != m.vp.Width+borderWidth {
			t.Fatalf("line %d visible width = %d, want %d; line = %q", i, w, m.vp.Width+borderWidth, line)
		}
	}
}

func TestDiffModel_SetContentRawSkipsDiffColoring(t *testing.T) {
	// A branch log line like "abc123 - fix bug" starts with a literal "-" -
	// SetContentRaw must not style it as a diff deletion.
	m := newDiffModel(80, 24)
	m.SetContentRaw("abc123 dev - fix bug\nmore text")
	view := m.vp.View()
	if !containsSubstring(view, "fix bug") {
		t.Fatalf("SetContentRaw content missing from viewport view: %q", view)
	}
}

func TestDiffModel_ScrollbarThumbKeepsItsSizeAtBottom(t *testing.T) {
	m := newDiffModel(20, 10)
	m.SetContentRaw(strings.Repeat("row\n", 10) + "row")
	m.vp.GotoBottom()
	panel := renderTitledPanel(true, m.vp.Width, m.vp.Height, "5", "Patch", m.vp.View())
	panel = withScrollbar(panel, m.vp.YOffset, m.totalLines, m.vp.Height, true)
	if cells := strings.Count(panel, "▐"); cells != 10 {
		t.Fatalf("bottom drew %d thumb cells, want the full 10-cell thumb", cells)
	}
}
