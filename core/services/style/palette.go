// Package style is the CLI look: one palette, named styles and the shared header and table.
package style

import (
	"image/color"
	"os"

	"charm.land/lipgloss/v2"
)

// Pair is a color for a light and for a dark terminal.
type Pair struct{ Light, Dark string }

// Theme holds the UI colors, as hex or ANSI codes. Text has none: the terminal's own stays readable on light and dark.
type Theme struct {
	Accent  Pair
	Muted   Pair
	Subtle  Pair
	Error   Pair
	Success Pair
}

// Default follows the web's main theme (notes: web/app/assets/css/main.css, its 600 shades on light, 400 on dark,
// the accent's dark one being 400 and its light one 600). It is the only place colors live.
var Default = Theme{
	Accent:  Pair{"#1269c7", "#d2e3b5"},
	Muted:   Pair{"#57574f", "#a9a99e"},
	Subtle:  Pair{"#6b6b62", "#6b6b62"},
	Error:   Pair{"#9e3327", "#f09c8d"},
	Success: Pair{"#306933", "#8fc48a"},
}

// dark is asked once, before any screen owns the terminal's input (true when it cannot tell, as lipgloss does).
var dark = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)

func (p Pair) color() color.Color {
	return lipgloss.LightDark(dark)(lipgloss.Color(p.Light), lipgloss.Color(p.Dark))
}

func ColorAccent() color.Color  { return Default.Accent.color() }
func ColorMuted() color.Color   { return Default.Muted.color() }
func ColorSubtle() color.Color  { return Default.Subtle.color() }
func ColorError() color.Color   { return Default.Error.color() }
func ColorSuccess() color.Color { return Default.Success.color() }

func (p Pair) hex() string {
	if dark {
		return p.Dark
	}
	return p.Light
}
