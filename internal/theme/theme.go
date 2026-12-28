// Package theme turns the settings palette into lipgloss styles shared by
// the CLI (help, tables, findings) and the TUI. Dark by default, teal accent,
// aquamarine for at most one or two highlights per screen, never purple.
package theme

import (
	"os"

	"github.com/Szmelc-INC/szmelc-iso/internal/settings"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Palette is the resolved color set.
type Palette struct {
	Accent, AccentText, Danger, DangerText, Warn, OK, Silver, Highlight,
	Bg, Panel, Panel2, Line, Muted, White, Black lipgloss.Color
}

// Default is the house palette.
var Default = Palette{
	Accent: "#105c5c", AccentText: "#1f8a8a",
	Danger: "#750f0f", DangerText: "#b83a3a",
	Warn: "#c9a227", OK: "#3f9f6f",
	Silver: "#c0c0c0", Highlight: "#7fffd4",
	Bg: "#0b0b0b", Panel: "#131313", Panel2: "#1b1b1b", Line: "#262626",
	Muted: "#6b6b6b", White: "#ffffff", Black: "#000000",
}

// FromSettings overlays user colors on the default palette.
func FromSettings(t settings.Theme) Palette {
	p := Default
	set := func(dst *lipgloss.Color, v string) {
		if v != "" {
			*dst = lipgloss.Color(v)
		}
	}
	set(&p.Accent, t.Accent)
	set(&p.AccentText, t.AccentText)
	set(&p.Danger, t.Danger)
	set(&p.DangerText, t.DangerText)
	set(&p.Warn, t.Warn)
	set(&p.OK, t.OK)
	set(&p.Silver, t.Silver)
	set(&p.Highlight, t.Highlight)
	set(&p.Bg, t.Bg)
	set(&p.Panel, t.Panel)
	set(&p.Panel2, t.Panel2)
	set(&p.Line, t.Line)
	set(&p.Muted, t.Muted)
	return p
}

// Styles are the ready-made styles.
type Styles struct {
	P                                             Palette
	Title, Heading, Key, Value, Muted, Silver     lipgloss.Style
	Red, Yellow, Green, Link, Hi, Bar, BarDim     lipgloss.Style
	Selected, SelectedDim, Border, BorderFocus    lipgloss.Style
	Badge, BadgeRed, BadgeYellow, BadgeOK, Prompt lipgloss.Style
}

// New builds Styles from a palette.
func New(p Palette) Styles {
	s := Styles{P: p}
	s.Title = lipgloss.NewStyle().Bold(true).Foreground(p.White).Background(p.Accent).Padding(0, 1)
	s.Heading = lipgloss.NewStyle().Bold(true).Foreground(p.AccentText)
	s.Key = lipgloss.NewStyle().Foreground(p.AccentText)
	s.Value = lipgloss.NewStyle().Foreground(p.Silver)
	s.Muted = lipgloss.NewStyle().Foreground(p.Muted)
	s.Silver = lipgloss.NewStyle().Foreground(p.Silver)
	s.Red = lipgloss.NewStyle().Foreground(p.DangerText).Bold(true)
	s.Yellow = lipgloss.NewStyle().Foreground(p.Warn)
	s.Green = lipgloss.NewStyle().Foreground(p.OK)
	s.Link = lipgloss.NewStyle().Foreground(p.AccentText).Underline(true)
	s.Hi = lipgloss.NewStyle().Foreground(p.Black).Background(p.Highlight).Bold(true)
	s.Bar = lipgloss.NewStyle().Foreground(p.Silver).Background(p.Panel2)
	s.BarDim = lipgloss.NewStyle().Foreground(p.Muted).Background(p.Panel2)
	s.Selected = lipgloss.NewStyle().Foreground(p.White).Background(p.Accent).Bold(true)
	s.SelectedDim = lipgloss.NewStyle().Foreground(p.Silver).Background(p.Panel2)
	s.Border = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Line)
	s.BorderFocus = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.AccentText)
	s.Badge = lipgloss.NewStyle().Foreground(p.White).Background(p.Accent).Padding(0, 1)
	s.BadgeRed = lipgloss.NewStyle().Foreground(p.White).Background(p.Danger).Padding(0, 1).Bold(true)
	s.BadgeYellow = lipgloss.NewStyle().Foreground(p.Black).Background(p.Warn).Padding(0, 1)
	s.BadgeOK = lipgloss.NewStyle().Foreground(p.Black).Background(p.OK).Padding(0, 1)
	s.Prompt = lipgloss.NewStyle().Foreground(p.Black).Background(p.Highlight).Bold(true)
	return s
}

// NoColor reports whether color output is disabled by environment.
func NoColor() bool { return os.Getenv("NO_COLOR") != "" }

// Disable strips all color from lipgloss output (for --no-color / NO_COLOR
// / non-TTY output).
func Disable() {
	lipgloss.SetColorProfile(termenv.Ascii)
}
