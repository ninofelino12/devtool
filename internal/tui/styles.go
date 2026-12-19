package tui

import "github.com/charmbracelet/lipgloss"

// Freebuff-inspired palette: dark canvas, lime green accent, muted neutrals.
var (
	colorPrimary  = lipgloss.Color("#9EFC62")
	colorFg       = lipgloss.Color("#f1f5f9")
	colorMuted    = lipgloss.Color("#acb3bf")
	colorBorder   = lipgloss.Color("#536175")
	colorSurface  = lipgloss.Color("#202327")
	colorSurfaceHi = lipgloss.Color("#334155")
	colorSuccess  = lipgloss.Color("#22c55e")
	colorError    = lipgloss.Color("#ef4444")
	colorWarning  = lipgloss.Color("#FFA500")
	colorLink     = lipgloss.Color("#3B82F6")
	colorGray     = lipgloss.Color("#6b7280")

	TitleStyle  = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary)
	MenuStyle   = lipgloss.NewStyle().Foreground(colorFg)
	SelStyle    = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary)
	HelpStyle   = lipgloss.NewStyle().Foreground(colorMuted)
	ErrStyle    = lipgloss.NewStyle().Foreground(colorError)
	BoxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder).Padding(1, 2)
	SurfaceStyle = lipgloss.NewStyle().Background(colorSurface).Padding(0, 1)
)


