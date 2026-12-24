package gui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"gleet/internal/fleet"
)

func TestAgentsViewSelectionFilteringAndDetail(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	snap := fleet.Snapshot{
		FetchedAt: now,
		Agents: []fleet.AgentView{
			{
				ID:          "a1",
				Hostname:    "web-01",
				IPs:         []string{"10.0.0.10"},
				OS:          "Ubuntu 24.04",
				Arch:        "x86_64",
				Version:     "8.17.0",
				PolicyID:    "p-es",
				PolicyName:  "Default ES",
				OutputType:  "elasticsearch",
				RawStatus:   "online",
				Active:      true,
				LastCheckin: now.Add(-10 * time.Minute),
			},
			{
				ID:          "a2",
				Hostname:    "worker-01",
				PolicyID:    "p-ls",
				PolicyName:  "Logstash",
				OutputType:  "logstash",
				RawStatus:   "offline",
				Active:      false,
				LastCheckin: now.Add(-2 * time.Hour),
			},
		},
	}

	v := NewAgentsView()
	if !v.emptyLabel.Visible() {
		t.Error("expected empty label visible before snapshot")
	}

	v.SetSnapshot(snap)
	if v.emptyLabel.Visible() {
		t.Error("expected empty label hidden after snapshot")
	}
	if v.FilteredCount() != 2 {
		t.Fatalf("FilteredCount() = %d, want 2", v.FilteredCount())
	}

	sel, ok := v.Selected()
	if !ok || sel.ID != "a1" {
		t.Fatalf("initial selected = %+v, want a1", sel)
	}

	// Select second agent row and verify detail fields update.
	v.table.Select(widget.TableCellID{Row: 1, Col: 0})
	sel, ok = v.Selected()
	if !ok || sel.ID != "a2" {
		t.Fatalf("after select row 1 got %+v, want a2", sel)
	}
	if got := v.detailValue["Policy ID"].Text; got != "p-ls" {
		t.Errorf("detail Policy ID = %q, want p-ls", got)
	}
	if got := v.detailValue["Status"].Text; !strings.Contains(got, "INACTIVE") {
		t.Errorf("detail Status = %q, want INACTIVE", got)
	}

	// Filtering to active agents resets selection cleanly to a1.
	v.SetFilter(fleet.FilterOptions{Status: fleet.StatusActive})
	if v.FilteredCount() != 1 {
		t.Fatalf("FilteredCount() = %d, want 1", v.FilteredCount())
	}
	sel, ok = v.Selected()
	if !ok || sel.ID != "a1" {
		t.Fatalf("after active filter selected = %+v, want a1", sel)
	}

	// Filtering to non-matching query shows empty state.
	v.SetFilter(fleet.FilterOptions{Query: "does-not-exist"})
	if v.FilteredCount() != 0 {
		t.Fatalf("FilteredCount() = %d, want 0", v.FilteredCount())
	}
	if !v.emptyLabel.Visible() {
		t.Error("expected empty label visible for empty filter result")
	}
	if !v.detailHint.Visible() {
		t.Error("expected detail hint visible when no agent is selected")
	}
}
