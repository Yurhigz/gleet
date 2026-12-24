package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"gleet/internal/config"
	"gleet/internal/fleet"
)

func TestNewThemeOverridesColors(t *testing.T) {
	th := NewTheme()
	if th.Color(theme.ColorNamePrimary, theme.VariantLight) != colorAccent {
		t.Fatalf("expected primary color %v", colorAccent)
	}
	if th.Color(theme.ColorNameSuccess, theme.VariantDark) != colorGreen {
		t.Fatalf("expected success color %v", colorGreen)
	}
	if th.Color(theme.ColorNameError, theme.VariantDark) != colorRed {
		t.Fatalf("expected error color %v", colorRed)
	}
	if th.Color(theme.ColorNameWarning, theme.VariantDark) != colorAmber {
		t.Fatalf("expected warning color %v", colorAmber)
	}
}

func TestAppConnectFilterAndRefreshFlow(t *testing.T) {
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

	fyneApp := test.NewApp()
	defer fyneApp.Quit()

	store := config.NewStore(filepath.Join(t.TempDir(), "profiles.json"), stubSecrets{})
	a := NewAppWithFyne(fyneApp, store)
	defer a.stopPolling()

	if a.Window().Title() != "Gleet — Fleet Agent Inspector" {
		t.Fatalf("Title() = %q", a.Window().Title())
	}

	req := ConnectRequest{
		Profile: config.Profile{
			Name:      "test-cluster",
			Host:      srv.URL,
			ESVersion: config.ESVersion8,
			TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
			Auth:      config.AuthConfig{Type: config.AuthNone},
		},
		Save: true,
	}

	prof, client, info, err := a.connect(req)
	if err != nil {
		t.Fatalf("connect() failed: %v", err)
	}
	a.enterAgentsScreen(prof, client, info)

	// Wait for the initial async snapshot fetch to complete.
	a.refreshWg.Wait()

	if got := a.agentsView.FilteredCount(); got != 2 {
		t.Fatalf("FilteredCount() = %d, want 2 (err=%q)", got, a.errLabel.Text)
	}
	if !strings.Contains(a.titleLabel.Text, "gleet-test") {
		t.Errorf("titleLabel = %q, want cluster name gleet-test", a.titleLabel.Text)
	}
	if !strings.Contains(a.statsLabel.Text, "1 active / 2 total") {
		t.Errorf("statsLabel = %q, want 1 active / 2 total", a.statsLabel.Text)
	}

	// Filter by status = active.
	a.statusSelect.SetSelected(string(fleet.StatusActive))
	if a.agentsView.FilteredCount() != 1 {
		t.Fatalf("after active filter got %d, want 1", a.agentsView.FilteredCount())
	}

	// Clear resets back to 2.
	a.clearFilters()
	if a.agentsView.FilteredCount() != 2 {
		t.Fatalf("after clear got %d, want 2", a.agentsView.FilteredCount())
	}

	// Filter by output = elasticsearch.
	a.outputSelect.SetSelected("elasticsearch")
	if a.agentsView.FilteredCount() != 1 {
		t.Fatalf("after elasticsearch output filter got %d, want 1", a.agentsView.FilteredCount())
	}

	// Live search filters to matching hostname.
	a.clearFilters()
	a.searchEntry.SetText("worker")
	if a.agentsView.FilteredCount() != 1 {
		t.Fatalf("after search 'worker' got %d, want 1", a.agentsView.FilteredCount())
	}

	// Back button returns cleanly to ConnectView and stops polling.
	a.showConnectScreen()
	if a.Window().Content() != a.connectView.CanvasObject() {
		t.Error("expected window content to return to connect view")
	}
}
