package tui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"gleet/internal/config"
)

type stubSecrets map[string]string

func (s stubSecrets) Set(k, v string) error { s[k] = v; return nil }
func (s stubSecrets) Get(k string) (string, error) {
	v, ok := s[k]
	if !ok {
		return "", config.ErrSecretNotFound
	}
	return v, nil
}
func (s stubSecrets) Delete(k string) error { delete(s, k); return nil }

func TestConnectModelSubmit(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "profiles.json"), stubSecrets{})
	m := NewConnectModel(DefaultTheme(), store)

	m.nameInput.SetValue("local-es9")
	m.hostInput.SetValue("https://localhost:9200")
	m.versionIdx = 1 // 9.x
	m.tlsIdx = 3     // insecure
	m.authIdx = 1    // bearer
	m.secretInput.SetValue("env:GLEET_TOKEN")
	m.focus = fieldSubmit

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected submit command, got nil (err=%q)", updated.errMessage)
	}

	msg := cmd()
	req, ok := msg.(ConnectRequestedMsg)
	if !ok {
		t.Fatalf("expected ConnectRequestedMsg, got %T", msg)
	}
	if req.Profile.ESVersion != config.ESVersion9 {
		t.Errorf("ESVersion = %q, want 9.x", req.Profile.ESVersion)
	}
	if req.Profile.TLS.Mode != config.TLSModeInsecure {
		t.Errorf("TLS.Mode = %q, want insecure", req.Profile.TLS.Mode)
	}
	if req.Profile.Auth.SecretRef != "env:GLEET_TOKEN" {
		t.Errorf("SecretRef = %q, want env:GLEET_TOKEN", req.Profile.Auth.SecretRef)
	}
}

func TestConnectModelLoadsSavedProfile(t *testing.T) {
	secrets := stubSecrets{}
	store := config.NewStore(filepath.Join(t.TempDir(), "profiles.json"), secrets)
	err := store.Save(config.Profile{
		Name:      "docker-es8",
		Host:      "http://localhost:9200",
		ESVersion: config.ESVersion8,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthBasic, Username: "elastic"},
	}, "changeme")
	if err != nil {
		t.Fatalf("Save() failed: %v", err)
	}

	m := NewConnectModel(DefaultTheme(), store)
	if m.profIdx != 0 {
		t.Fatalf("profIdx = %d, want 0", m.profIdx)
	}
	if m.hostInput.Value() != "http://localhost:9200" {
		t.Errorf("hostInput = %q, want http://localhost:9200", m.hostInput.Value())
	}
	if m.secretInput.Value() != "changeme" {
		t.Errorf("secretInput = %q, want changeme", m.secretInput.Value())
	}
}
