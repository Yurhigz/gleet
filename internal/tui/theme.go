package tui

import "github.com/charmbracelet/lipgloss"

// Theme centralizes all terminal colors and Lipgloss styles used by Gleet.
type Theme struct {
	Header        lipgloss.Style
	Subtitle      lipgloss.Style
	Panel         lipgloss.Style
	FocusedPanel  lipgloss.Style
	TableHeader   lipgloss.Style
	SelectedRow   lipgloss.Style
	ActiveBadge   lipgloss.Style
	InactiveBadge lipgloss.Style
	Chip          lipgloss.Style
	ActiveChip    lipgloss.Style
	RefreshButton lipgloss.Style
	Label         lipgloss.Style
	Value         lipgloss.Style
	Muted         lipgloss.Style
	Error         lipgloss.Style
	Footer        lipgloss.Style
}

// DefaultTheme returns the default color palette for Gleet.
func DefaultTheme() Theme {
	accent := lipgloss.Color("39")   // bright blue/cyan
	green := lipgloss.Color("42")    // emerald
	red := lipgloss.Color("196")     // red
	amber := lipgloss.Color("214")   // amber
	muted := lipgloss.Color("244")   // gray
	border := lipgloss.Color("238")  // dark gray
	surface := lipgloss.Color("236") // subtle highlight background
	white := lipgloss.Color("255")

	return Theme{
		Header: lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(accent).
			Padding(0, 1),
		Subtitle: lipgloss.NewStyle().
			Foreground(muted),
		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1),
		FocusedPanel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1),
		TableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(border),
		SelectedRow: lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(surface),
		ActiveBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(green),
		InactiveBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(red),
		Chip: lipgloss.NewStyle().
			Foreground(muted).
			Border(lipgloss.NormalBorder()).
			BorderForeground(border).
			Padding(0, 1),
		ActiveChip: lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(accent).
			Padding(0, 1),
		RefreshButton: lipgloss.NewStyle().
			Bold(true).
			Foreground(amber).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(amber).
			Padding(0, 1),
		Label: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),
		Value: lipgloss.NewStyle().
			Foreground(white),
		Muted: lipgloss.NewStyle().
			Foreground(muted),
		Error: lipgloss.NewStyle().
			Bold(true).
			Foreground(red),
		Footer: lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1),
	}
}
