package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gleet/internal/fleet"
)

// AgentsModel renders the Fleet agents table and selected agent detail panel.
type AgentsModel struct {
	theme    Theme
	snapshot fleet.Snapshot
	filtered []fleet.AgentView
	filter   fleet.FilterOptions
	cursor   int
	offset   int
	width    int
	height   int
}

// NewAgentsModel creates an empty AgentsModel ready to receive snapshots.
func NewAgentsModel(theme Theme) AgentsModel {
	return AgentsModel{
		theme:  theme,
		filter: fleet.FilterOptions{Status: fleet.StatusAll},
		width:  120,
		height: 30,
	}
}

// SetSize updates the available terminal dimensions for layout calculations.
func (m *AgentsModel) SetSize(width, height int) {
	if width > 0 {
		m.width = width
	}
	if height > 0 {
		m.height = height
	}
}

// SetSnapshot replaces the current Fleet snapshot and reapplies active filters.
func (m *AgentsModel) SetSnapshot(snap fleet.Snapshot) {
	var selectedID string
	if sel, ok := m.Selected(); ok {
		selectedID = sel.ID
	}

	m.snapshot = snap
	m.recomputeFiltered(selectedID)
}

// SetFilter updates filter options and preserves selection when possible.
func (m *AgentsModel) SetFilter(opts fleet.FilterOptions) {
	var selectedID string
	if sel, ok := m.Selected(); ok {
		selectedID = sel.ID
	}

	m.filter = opts
	m.recomputeFiltered(selectedID)
}

// Filter returns the current filter options.
func (m AgentsModel) Filter() fleet.FilterOptions {
	return m.filter
}

// Snapshot returns the latest unfiltered snapshot.
func (m AgentsModel) Snapshot() fleet.Snapshot {
	return m.snapshot
}

// FilteredCount returns the number of agents matching the current filter.
func (m AgentsModel) FilteredCount() int {
	return len(m.filtered)
}

// Selected returns the currently highlighted AgentView, if any.
func (m AgentsModel) Selected() (fleet.AgentView, bool) {
	if len(m.filtered) == 0 || m.cursor < 0 || m.cursor >= len(m.filtered) {
		return fleet.AgentView{}, false
	}
	return m.filtered[m.cursor], true
}

func (m *AgentsModel) recomputeFiltered(preserveID string) {
	m.filtered = fleet.FilterAgents(m.snapshot.Agents, m.filter)
	m.cursor = 0
	m.offset = 0
	if preserveID != "" {
		for i, a := range m.filtered {
			if a.ID == preserveID {
				m.cursor = i
				break
			}
		}
	}
	m.ensureVisible()
}

// Update handles navigation keys within the agents table.
func (m AgentsModel) Update(msg tea.Msg) (AgentsModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			m.moveCursor(-1)
		case "down", "j":
			m.moveCursor(1)
		case "pgup":
			m.moveCursor(-m.visibleRows())
		case "pgdown":
			m.moveCursor(m.visibleRows())
		case "home", "g":
			m.cursor = 0
			m.ensureVisible()
		case "end", "G":
			if len(m.filtered) > 0 {
				m.cursor = len(m.filtered) - 1
				m.ensureVisible()
			}
		}
	}
	return m, nil
}

func (m *AgentsModel) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	m.ensureVisible()
}

func (m AgentsModel) visibleRows() int {
	rows := m.height - 12
	if rows < 5 {
		return 5
	}
	return rows
}

func (m *AgentsModel) ensureVisible() {
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// View renders the side-by-side agents table and detail panel.
func (m AgentsModel) View() string {
	leftWidth := m.width * 58 / 100
	if leftWidth < 52 {
		leftWidth = 52
	}
	rightWidth := m.width - leftWidth - 4
	if rightWidth < 34 {
		rightWidth = 34
	}

	left := m.theme.FocusedPanel.Width(leftWidth).Render(m.renderTable(leftWidth - 4))
	right := m.theme.Panel.Width(rightWidth).Render(m.renderDetail())
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m AgentsModel) renderTable(innerWidth int) string {
	var b strings.Builder

	header := fmt.Sprintf("%-10s %-20s %-18s %-13s %s", "STATUS", "HOSTNAME", "POLICY", "OUTPUT", "CHECKIN")
	b.WriteString(m.theme.TableHeader.Width(innerWidth).Render(truncate(header, innerWidth)))
	b.WriteString("\n")

	if len(m.filtered) == 0 {
		b.WriteString(m.theme.Muted.Render("No agents match the current filter."))
		return b.String()
	}

	end := m.offset + m.visibleRows()
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	refTime := m.snapshot.FetchedAt
	if refTime.IsZero() {
		refTime = time.Now()
	}

	for i := m.offset; i < end; i++ {
		a := m.filtered[i]
		statusText := "[INACTIVE]"
		statusStyled := m.theme.InactiveBadge.Render(statusText)
		if a.Active {
			statusText = "[ACTIVE]  "
			statusStyled = m.theme.ActiveBadge.Render(statusText)
		}

		policy := a.PolicyName
		if policy == "" {
			policy = a.PolicyID
		}
		output := a.OutputType
		if output == "" {
			output = "-"
		}

		line := fmt.Sprintf(" %-18s %-16s %-13s %s",
			truncate(a.Hostname, 18),
			truncate(policy, 16),
			truncate(output, 13),
			formatCheckinAge(a.LastCheckin, refTime),
		)

		row := statusStyled + line
		if i == m.cursor {
			row = m.theme.SelectedRow.Width(innerWidth).Render(statusText + line)
		}
		b.WriteString(row + "\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m AgentsModel) renderDetail() string {
	a, ok := m.Selected()
	if !ok {
		return m.theme.Muted.Render("Select an agent to inspect details.")
	}

	status := m.theme.InactiveBadge.Render("[INACTIVE]")
	if a.Active {
		status = m.theme.ActiveBadge.Render("[ACTIVE]")
	}

	refTime := m.snapshot.FetchedAt
	if refTime.IsZero() {
		refTime = time.Now()
	}

	var b strings.Builder
	b.WriteString(m.theme.Label.Render("Agent Details") + "\n\n")
	b.WriteString(detailLine(m.theme, "Status", fmt.Sprintf("%s (raw: %s)", status, dashIfEmpty(a.RawStatus))))
	b.WriteString(detailLine(m.theme, "Agent ID", dashIfEmpty(a.ID)))
	b.WriteString(detailLine(m.theme, "Hostname", dashIfEmpty(a.Hostname)))
	b.WriteString(detailLine(m.theme, "IPs", dashIfEmpty(strings.Join(a.IPs, ", "))))
	b.WriteString(detailLine(m.theme, "OS / Arch", fmt.Sprintf("%s (%s)", dashIfEmpty(a.OS), dashIfEmpty(a.Arch))))
	b.WriteString(detailLine(m.theme, "Version", dashIfEmpty(a.Version)))
	b.WriteString("\n")
	b.WriteString(detailLine(m.theme, "Policy Name", dashIfEmpty(a.PolicyName)))
	b.WriteString(detailLine(m.theme, "Policy ID", dashIfEmpty(a.PolicyID)))
	b.WriteString(detailLine(m.theme, "Namespace", dashIfEmpty(a.Namespace)))
	b.WriteString("\n")
	b.WriteString(detailLine(m.theme, "Output Type", dashIfEmpty(a.OutputType)))
	b.WriteString(detailLine(m.theme, "Output ID", dashIfEmpty(a.OutputID)))
	b.WriteString(detailLine(m.theme, "Output Hosts", dashIfEmpty(strings.Join(a.OutputHosts, ", "))))
	b.WriteString("\n")
	b.WriteString(detailLine(m.theme, "Last Checkin", formatTimestamp(a.LastCheckin, refTime)))
	b.WriteString(detailLine(m.theme, "Enrolled At", formatTimestamp(a.EnrolledAt, refTime)))
	return b.String()
}

func detailLine(t Theme, label, value string) string {
	return fmt.Sprintf("%-15s %s\n", t.Label.Render(label+":"), t.Value.Render(value))
}

func formatCheckinAge(ts, now time.Time) string {
	if ts.IsZero() {
		return "never"
	}
	d := now.Sub(ts).Round(time.Second)
	if d < 0 {
		return "0s ago"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%dm ago", int(d.Hours()), int(d.Minutes())%60)
}

func formatTimestamp(ts, now time.Time) string {
	if ts.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%s (%s)", ts.UTC().Format("2006-01-02 15:04:05 UTC"), formatCheckinAge(ts, now))
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
