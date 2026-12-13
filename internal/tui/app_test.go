package tui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gleet/internal/config"
	"gleet/internal/fleet"
)

func TestAppModelConnectAndFilterFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte(`{"cluster_name":"gleet-test","version":{"number":"8.17.0"}}`))
		case "/.fleet-agents/_search":
			now := time.Now().UTC().Format(time.RFC3339)
			old := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
			_, _ = w.Write([]byte(`{"hits":{"hits":[
				{"_id":"a1","_source":{"id":"a1","policy_id":"p-es","last_checkin":"` + now + `","local_metadata":{"host":{"hostname":"web-01"}}}},
				{"_id":"a2","_source":{"id":"a2","policy_id":"p-ls","last_checkin":"` + old + `","local_metadata":{"host":{"hostname":"worker-01"}}}}
			]}}`))
		case "/.fleet-policies/_search":
			_, _ = w.Write([]byte(`{"hits":{"hits":[
				{"_id":"p-es","_source":{"id":"p-es","name":"ES Policy","data_output_id":"fleet-default-output"}},
				{"_id":"p-ls","_source":{"id":"p-ls","name":"LS Policy","data_output_id":"gleet-logstash-output"}}
			]}}`))
		case "/.fleet-outputs/_search":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store := config.NewStore(filepath.Join(t.TempDir(), "profiles.json"), stubSecrets{})
	m := NewAppModel(store)

	// Simulate window size + connect request.
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	app := next.(AppModel)

	req := ConnectRequestedMsg{
		Profile: config.Profile{
			Name:      "test-cluster",
			Host:      srv.URL,
			ESVersion: config.ESVersion8,
			TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
			Auth:      config.AuthConfig{Type: config.AuthNone},
		},
		Save: true,
	}

	_, cmd := app.Update(req)
	resMsg := cmd()
	next, batchCmd := app.Update(resMsg)
	app = next.(AppModel)

	if app.screen != screenAgents {
		t.Fatalf("expected screenAgents after connect, got %v", app.screen)
	}
	if batchCmd == nil {
		t.Fatal("expected snapshot + poll commands after connect")
	}

	// Execute snapshot fetch directly.
	snapMsg := app.fetchSnapshotCmd()()
	next, _ = app.Update(snapMsg)
	app = next.(AppModel)

	if app.agents.FilteredCount() != 2 {
		t.Fatalf("FilteredCount() = %d, want 2", app.agents.FilteredCount())
	}

	// Cycle status filter ('s') -> active only.
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = next.(AppModel)
	if app.agents.Filter().Status != fleet.StatusActive || app.agents.FilteredCount() != 1 {
		t.Fatalf("expected 1 active agent, got count=%d status=%s", app.agents.FilteredCount(), app.agents.Filter().Status)
	}

	// Clear filters ('c') -> back to 2.
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	app = next.(AppModel)
	if app.agents.FilteredCount() != 2 {
		t.Fatalf("after clear expected 2 agents, got %d", app.agents.FilteredCount())
	}

	// Cycle output filter ('o') -> elasticsearch (1st output).
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	app = next.(AppModel)
	if app.agents.Filter().OutputType != "elasticsearch" || app.agents.FilteredCount() != 1 {
		t.Fatalf("expected elasticsearch output filter, got %+v", app.agents.Filter())
	}

	// Mouse click inside refresh button bounds should trigger refresh.
	next, refreshCmd := app.Update(tea.MouseMsg{
		X:      app.refreshMinX + 1,
		Y:      app.refreshMinY + 1,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	app = next.(AppModel)
	if !app.refreshing || refreshCmd == nil {
		t.Fatal("expected mouse click on refresh button to trigger refresh")
	}

	view := app.View()
	if !strings.Contains(view, "gleet-test") || !strings.Contains(view, "web-01") {
		t.Errorf("unexpected rendered view:\n%s", view)
	}
}
