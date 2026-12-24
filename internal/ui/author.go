package ui

import (
	"crypto/md5"
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasb-eyer/go-colorful"
)

// wideHistoryWidth is the panel width from which History shows dates and full
// author names instead of initials.
const wideHistoryWidth = 60

const maxAuthorWidth = 24

// shortAuthor is the two-cell form shown in narrow panels: initials when the
// name has several parts, else its first letters.
func shortAuthor(author string) string {
	parts := strings.FieldsFunc(author, func(r rune) bool { return strings.ContainsRune(" ._-", r) })
	if len(parts) > 1 && !strings.Contains(author, "@") {
		author = string([]rune(parts[0])[:1]) + string([]rune(parts[1])[:1])
	}
	return padRight(ansi.Truncate(author, 2, ""), 2)
}

func padRight(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

// authorColor gives each author the same hue lazygit would, in softer shades
// that sit next to a muted terminal palette.
func authorColor(author string) color.Color {
	hash := md5.Sum([]byte(author))
	fraction := func(bytes []byte) float64 {
		sum := 0
		for _, b := range bytes {
			sum += int(b)
		}
		return float64(sum%100) / 100
	}
	c := colorful.Hsl(fraction(hash[0:4])*360, 0.35+0.2*fraction(hash[4:8]), 0.64+0.08*fraction(hash[8:12]))
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", uint8(c.R*255), uint8(c.G*255), uint8(c.B*255)))
}

func authorName(author string) string {
	if author == "" {
		return "unknown"
	}
	return singleLineDisplay(author)
}
