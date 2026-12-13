package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gleet/internal/fleet"
)

func TestAgentsModelNavigationAndSelection(t *testing.T) {
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)
	snap := fleet.Snapshot{
		FetchedAt: now,
		Agents: []fleet.AgentView{
			{
				ID:          "a1",
				Hostname:    "web-01",
				PolicyID:    "p-es",
				PolicyName:  "Default ES",
				OutputType:  "elasticsearch",
				Active:      true,
				LastCheckin: now.Add(-10 * time.Minute),
			},
			{
				ID:          "a2",
				Hostname:    "worker-01",
				PolicyID:    "p-ls",
				PolicyName:  "Logstash",
				OutputType:  "logstash",
				Active:      false,
				LastCheckin: now.Add(-2 * time.Hour),
			},
		},
	}

	m := NewAgentsModel(DefaultTheme())
	m.SetSize(120, 30)
	m.SetSnapshot(snap)

	sel, ok := m.Selected()
	if !ok || sel.ID != "a1" {
		t.Fatalf("initial selected = %+v, want a1", sel)
	}

	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	sel, ok = m.Selected()
	if !ok || sel.ID != "a2" {
		t.Fatalf("after KeyDown selected = %+v, want a2", sel)
	}

	view := m.View()
	if !strings.Contains(view, "worker-01") || !strings.Contains(view, "p-ls") || !strings.Contains(view, "[INACTIVE]") {
		t.Errorf("expected detail view to contain selected agent info, got:\n%s", view)
	}

	// Applying a filter should preserve selection if matching, or reset cleanly.
	m.SetFilter(fleet.FilterOptions{Status: fleet.StatusActive})
	if m.FilteredCount() != 1 {
		t.Fatalf("FilteredCount() = %d, want 1", m.FilteredCount())
	}
	sel, ok = m.Selected()
	if !ok || sel.ID != "a1" {
		t.Fatalf("after filter selected = %+v, want a1", sel)
	}
}
