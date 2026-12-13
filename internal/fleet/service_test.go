package fleet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gleet/internal/config"
	"gleet/internal/elastic"
)

func newFixtureServer(t *testing.T, includeOutputs bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var file string
		switch r.URL.Path {
		case "/.fleet-agents/_search":
			file = "agents.json"
		case "/.fleet-policies/_search":
			file = "policies.json"
		case "/.fleet-outputs/_search":
			if !includeOutputs {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":"index_not_found_exception"}`))
				return
			}
			file = "outputs.json"
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}

		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatalf("read fixture %s: %v", file, err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
}

func TestFetchSnapshotAndJoin(t *testing.T) {
	srv := newFixtureServer(t, true)
	defer srv.Close()

	client, err := elastic.NewClient(config.Profile{
		Name:      "fixture",
		Host:      srv.URL,
		ESVersion: config.ESVersion8,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthNone},
	}, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	svc := NewService(client, time.Hour)
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)

	snap, err := svc.FetchSnapshot(context.Background(), now)
	if err != nil {
		t.Fatalf("FetchSnapshot() failed: %v", err)
	}

	if len(snap.Agents) != 4 {
		t.Fatalf("len(snap.Agents) = %d, want 4", len(snap.Agents))
	}

	byID := make(map[string]AgentView, len(snap.Agents))
	for _, a := range snap.Agents {
		byID[a.ID] = a
	}

	if !byID["agent-es-1"].Active {
		t.Error("agent-es-1 (30m ago) should be active")
	}
	if byID["agent-es-1"].OutputType != "elasticsearch" || byID["agent-es-1"].PolicyName != "Default ES Policy" {
		t.Errorf("unexpected policy/output join for agent-es-1: %+v", byID["agent-es-1"])
	}

	if byID["agent-es-2"].Active {
		t.Error("agent-es-2 (1h15m ago) should be inactive")
	}

	if !byID["agent-ls-1"].Active {
		t.Error("agent-ls-1 (exactly 1h ago) should be active")
	}
	if byID["agent-ls-1"].OutputType != "logstash" {
		t.Errorf("agent-ls-1 OutputType = %q, want logstash", byID["agent-ls-1"].OutputType)
	}

	if byID["agent-no-checkin"].Active {
		t.Error("agent-no-checkin should be inactive")
	}
}

func TestFetchSnapshotFallbackWithoutOutputsIndex(t *testing.T) {
	srv := newFixtureServer(t, false)
	defer srv.Close()

	client, err := elastic.NewClient(config.Profile{
		Name:      "no-outputs",
		Host:      srv.URL,
		ESVersion: config.ESVersion9,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthNone},
	}, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	svc := NewService(client, time.Hour)
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)

	snap, err := svc.FetchSnapshot(context.Background(), now)
	if err != nil {
		t.Fatalf("FetchSnapshot() should tolerate missing .fleet-outputs, got: %v", err)
	}

	byID := make(map[string]AgentView, len(snap.Agents))
	for _, a := range snap.Agents {
		byID[a.ID] = a
	}
	if byID["agent-ls-1"].OutputType != "logstash" {
		t.Errorf("inferred OutputType = %q, want logstash", byID["agent-ls-1"].OutputType)
	}
	if byID["agent-es-1"].OutputType != "elasticsearch" {
		t.Errorf("inferred OutputType = %q, want elasticsearch", byID["agent-es-1"].OutputType)
	}
}

func TestFilterAgents(t *testing.T) {
	srv := newFixtureServer(t, true)
	defer srv.Close()

	client, err := elastic.NewClient(config.Profile{
		Name:      "filter",
		Host:      srv.URL,
		ESVersion: config.ESVersion8,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthNone},
	}, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	svc := NewService(client, time.Hour)
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)
	snap, err := svc.FetchSnapshot(context.Background(), now)
	if err != nil {
		t.Fatalf("FetchSnapshot() failed: %v", err)
	}

	activeOnly := FilterAgents(snap.Agents, FilterOptions{Status: StatusActive})
	if len(activeOnly) != 2 {
		t.Errorf("activeOnly len = %d, want 2", len(activeOnly))
	}

	inactiveOnly := FilterAgents(snap.Agents, FilterOptions{Status: StatusInactive})
	if len(inactiveOnly) != 2 {
		t.Errorf("inactiveOnly len = %d, want 2", len(inactiveOnly))
	}

	logstashOnly := FilterAgents(snap.Agents, FilterOptions{OutputType: "logstash"})
	if len(logstashOnly) != 2 {
		t.Errorf("logstashOnly len = %d, want 2", len(logstashOnly))
	}

	ipSearch := FilterAgents(snap.Agents, FilterOptions{Query: "192.168.1.10"})
	if len(ipSearch) != 1 || ipSearch[0].ID != "agent-es-1" {
		t.Errorf("ipSearch = %+v, want [agent-es-1]", ipSearch)
	}

	outputs := DistinctOutputTypes(snap.Agents)
	if len(outputs) != 2 || outputs[0] != "elasticsearch" || outputs[1] != "logstash" {
		t.Errorf("DistinctOutputTypes = %v, want [elasticsearch logstash]", outputs)
	}

	policies := DistinctPolicyIDs(snap.Agents)
	if len(policies) != 2 {
		t.Errorf("DistinctPolicyIDs = %v, want 2 policies", policies)
	}
}
