package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// openCommitPrompt opens the commit window: a summary line and an optional
// description, like lazygit's.
func (m *Model) openCommitPrompt() {
	m.prompt = promptCommit
	m.input = textinput.New()
	m.input.Prompt = ""
	m.input.SetWidth(60)
	m.input.Focus()
	m.body = newCommitBody()
	m.bodyFocused = false
	m.resizeCommitBody()
}

func newCommitBody() textarea.Model {
	body := textarea.New()
	body.Prompt = ""
	body.ShowLineNumbers = false
	styles := body.Styles()
	styles.Focused.CursorLine = lipgloss.NewStyle()
	body.SetStyles(styles)
	body.Blur()
	return body
}

func (m *Model) resizeCommitBody() {
	m.body.SetWidth(m.popupWidth(80))
	height := 8
	if m.height > 0 {
		height = max(1, min(height, m.height-6))
	}
	m.body.SetHeight(height)
}

// updatePromptInput routes typing and pastes to the focused field.
func (m *Model) updatePromptInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if m.prompt == promptCommit && m.bodyFocused {
		m.body, cmd = m.body.Update(msg)
	} else {
		m.input, cmd = m.input.Update(msg)
	}
	return cmd
}

func (m *Model) toggleCommitField() tea.Cmd {
	m.bodyFocused = !m.bodyFocused
	if m.bodyFocused {
		m.input.Blur()
		return m.body.Focus()
	}
	m.body.Blur()
	return m.input.Focus()
}

// commitMessage joins the summary and the description with a blank line.
func (m Model) commitMessage() string {
	message := strings.TrimSpace(m.input.Value())
	if body := strings.TrimSpace(m.body.Value()); body != "" {
		message = strings.TrimSpace(message + "\n\n" + body)
	}
	return message
}

// submitCommit keeps the window open while there is no message to commit.
func (m *Model) submitCommit() (tea.Model, tea.Cmd) {
	message := m.commitMessage()
	if message == "" {
		return *m, nil
	}
	m.prompt = promptNone
	m.input.Blur()
	m.body.Blur()
	return *m, m.activityCmd("Committing", commitCmd(m.runner, message))
}

func (m Model) renderCommitModal() string {
	width := m.popupWidth(80)
	m.input.SetWidth(max(1, width-1))
	m.input.SetCursor(m.input.Position())
	box := func(focused bool, height int, title, hint, content string) string {
		style := unfocusedPanelStyle
		if focused {
			style = focusedPanelStyle
		}
		rendered := style.Width(width + borderWidth).Height(height + borderHeight).Render(content)
		_, rest, _ := strings.Cut(rendered, "\n")
		return commitBoxTop(width+borderWidth, title, hint, focused) + "\n" + rest
	}
	summary := box(!m.bodyFocused, 1, "Commit summary", fmt.Sprint(len([]rune(m.input.Value()))), m.input.View())

	hint := "Press <tab> to toggle focus"
	if m.bodyFocused {
		hint = "Press <ctrl+s> to commit"
	}
	return summary + "\n" + box(m.bodyFocused, m.body.Height(), "Commit description", hint, m.body.View())
}

// commitBoxTop draws a top border whose title and hint stay in the normal text
// color without focus. Panel titles may fade into the border, but the hint has
// to stay legible while the other box is being typed in.
func commitBoxTop(width int, title, hint string, focused bool) string {
	frame, label := fg(borderUnfocused), lipgloss.NewStyle()
	if focused {
		frame = fg(borderFocused)
		label = frame
	}
	inner := max(0, width-2)
	title = ansi.Truncate(title, max(0, inner-1), "")
	right := " " + hint + " "
	dashes := inner - 1 - ansi.StringWidth(title) - ansi.StringWidth(right)
	if dashes < 1 {
		dashes, right = max(0, dashes+ansi.StringWidth(right)), ""
	}
	return frame.Render("╭─") + label.Render(title) + frame.Render(strings.Repeat("─", dashes)) + label.Render(right) + frame.Render("╮")
}
