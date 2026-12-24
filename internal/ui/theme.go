package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Palette holds the colors every panel draws with. ANSI indexes follow the
// terminal's own palette, so a themed terminal recolors loretui too.
type Palette struct {
	Accent   color.Color // focused borders, titles
	Border   color.Color // unfocused borders
	CursorBg color.Color // selected row background
	Staged   color.Color // staged files, pushed revisions, the current branch
	Unstaged color.Color // unstaged files, unpushed revisions, errors
	Add      color.Color // diff additions
	Delete   color.Color // diff deletions
	Edit     color.Color // ahead/behind arrows, other people's locks, log titles
	Info     color.Color // hunks, activity, help keys
}

// DefaultPalette is loretui's built-in look.
func DefaultPalette() Palette {
	return Palette{
		Accent:   lipgloss.Color("4"),
		Border:   lipgloss.Color("#44464f"),
		CursorBg: lipgloss.Color("#292a2e"),
		Staged:   lipgloss.Color("2"),
		Unstaged: lipgloss.Color("1"),
		Add:      lipgloss.Color("2"),
		Delete:   lipgloss.Color("1"),
		Edit:     lipgloss.Color("3"),
		Info:     lipgloss.Color("6"),
	}
}

var (
	borderFocused, borderUnfocused, selectedBg color.Color
	fileStagedColor, fileUnstagedColor         color.Color
	editColor, infoColor                       color.Color

	focusedPanelStyle, unfocusedPanelStyle                   lipgloss.Style
	errorStyle, keybindBarStyle, commandLogActionStyle       lipgloss.Style
	diffAddStyle, diffDelStyle, diffHunkStyle, diffMetaStyle lipgloss.Style

	diffHeaderStyle = lipgloss.NewStyle().Bold(true)
)

func init() { SetTheme(DefaultPalette()) }

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// SetTheme replaces the palette and rebuilds every style from it.
func SetTheme(p Palette) {
	borderFocused, borderUnfocused, selectedBg = p.Accent, p.Border, p.CursorBg
	fileStagedColor, fileUnstagedColor = p.Staged, p.Unstaged
	editColor, infoColor = p.Edit, p.Info

	focusedPanelStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Accent)
	unfocusedPanelStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Border)
	errorStyle = fg(p.Unstaged).Bold(true)
	keybindBarStyle = fg(p.Accent).Height(1)
	commandLogActionStyle = fg(p.Edit)

	diffAddStyle = fg(p.Add)
	diffDelStyle = fg(p.Delete)
	diffHunkStyle = fg(p.Info)
	diffMetaStyle = fg(p.Edit)
}
