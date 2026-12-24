package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/solessfir/loretui/internal/lore"
)

func TestLayoutFillsTerminalInEveryModeAndSize(t *testing.T) {
	var changes []lore.FileChange
	for i := range 40 {
		changes = append(changes, lore.FileChange{Status: 'M', Path: fmt.Sprintf("dir/file%02d", i)})
	}
	for _, size := range [][2]int{{160, 50}, {100, 24}, {80, 20}} {
		m := NewModel(&lore.FakeRunner{}, "repo", "/repo")
		for _, msg := range []tea.Msg{
			tea.WindowSizeMsg{Width: size[0], Height: size[1]},
			statusMsg{status: lore.Status{Branch: "main", Unstaged: changes}},
		} {
			updated, _ := m.Update(msg)
			m = updated.(Model)
		}
		for mode := range screenModeCount {
			for panel := range focusPanel(focusPanelCount) {
				m.screenMode = mode
				(&m).setFocus(panel)
				(&m).syncPanelSizes()
				content := m.View().Content
				if lipgloss.Height(content) != size[1] {
					t.Errorf("%v mode %d panel %d: height %d", size, mode, panel, lipgloss.Height(content))
				}
				for i, line := range strings.Split(content, "\n") {
					if lipgloss.Width(line) > size[0] {
						t.Errorf("%v mode %d panel %d: line %d is %d wide", size, mode, panel, i, lipgloss.Width(line))
					}
				}
			}
		}
	}
}

func TestQuickActivityStaysHidden(t *testing.T) {
	m := NewModel(&lore.FakeRunner{}, "repo", "/repo")
	m.activities = map[uint64]string{}
	for id, name := range map[uint64]string{8: "Pushing", 9: "Loading diff"} {
		updated, _ := m.Update(activityStartMsg{id: id, name: name})
		m = updated.(Model)
	}
	if got := m.visibleActivityName(); got != "Pushing" {
		t.Fatalf("visible activity = %q, want the push", got)
	}
	m.activityStarted = nil
	if got := m.visibleActivityName(); got != "Loading diff" {
		t.Fatalf("visible activity = %q, want the slow load", got)
	}
}

func TestCommitWindowJoinsSummaryAndDescription(t *testing.T) {
	m := NewModel(&lore.FakeRunner{}, "repo", "/repo")
	m.openCommitPrompt()
	press := func(msg tea.Msg) {
		updated, _ := m.Update(msg)
		m = updated.(Model)
	}
	press(keyText("Title"))
	press(tea.KeyPressMsg{Code: tea.KeyTab})
	press(keyText("one"))
	press(tea.KeyPressMsg{Code: tea.KeyEnter})
	press(tea.PasteMsg{Content: "two"})
	if got := m.commitMessage(); got != "Title\n\none\ntwo" {
		t.Fatalf("message = %q", got)
	}
	press(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.prompt != promptNone {
		t.Fatal("ctrl+s did not commit")
	}
}

func TestLayoutRejectsSizesItCannotDraw(t *testing.T) {
	m := NewModel(&lore.FakeRunner{}, "repo", "/repo")
	m.width, m.height = 1, 20
	if m.layoutFits() {
		t.Error("one column counted as enough")
	}
	m.width, m.height, m.screenMode, m.focus = 80, 3, screenFull, focusCommandLog
	if m.layoutFits() {
		t.Error("command log without a content row counted as enough")
	}
}

func TestSlackColumnClickKeepsFullscreenPanel(t *testing.T) {
	m := NewModel(&lore.FakeRunner{}, "repo", "/repo")
	m.width, m.height, m.screenMode = 100, 30, screenFull
	(&m).resize()
	updated, _ := m.Update(tea.MouseClickMsg{X: 99, Y: 5, Button: tea.MouseLeft})
	if got := updated.(Model).focus; got != focusFiles {
		t.Fatalf("click beside the panel moved focus to %v", got)
	}
}

func TestUnfocusedCommitBoxLabelsUseTextColor(t *testing.T) {
	for _, width := range []int{80, 30, 10} {
		top := commitBoxTop(width, "Commit description", "Press <tab> to toggle focus", false)
		if lipgloss.Width(top) != width {
			t.Errorf("width %d rendered %d wide", width, lipgloss.Width(top))
		}
	}
	top := commitBoxTop(80, "Commit description", "Press <tab> to toggle focus", false)
	for _, label := range []string{"Commit description", " Press <tab> to toggle focus "} {
		if !strings.Contains(top, "\x1b[m"+label+"\x1b[") {
			t.Errorf("%q is not in the text color: %q", label, top)
		}
	}
}
