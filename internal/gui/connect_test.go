package gui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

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

func TestConnectViewBuildRequestAndVisibility(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	store := config.NewStore(filepath.Join(t.TempDir(), "profiles.json"), stubSecrets{})
	var got ConnectRequest
	submitted := false

	v := NewConnectView(store, func(req ConnectRequest) {
		submitted = true
		got = req
	})

	// Initially TLS system / Auth none -> conditional fields hidden.
	if v.caEntry.Visible() || v.certEntry.Visible() || v.keyEntry.Visible() {
		t.Error("expected TLS cert fields hidden for system mode")
	}
	if v.userEntry.Visible() || v.secretEntry.Visible() {
		t.Error("expected auth fields hidden for none mode")
	}

	v.nameEntry.SetText("local-es9")
	v.hostEntry.SetText("https://localhost:9200")
	v.versionSelect.SetSelected(string(config.ESVersion9))
	v.tlsSelect.SetSelected(string(config.TLSModeInsecure))
	v.authSelect.SetSelected(string(config.AuthBearer))
	v.secretEntry.SetText("env:GLEET_TOKEN")

	if !v.secretEntry.Visible() {
		t.Error("expected secret entry visible for bearer auth")
	}
	if v.userEntry.Visible() {
		t.Error("expected username entry hidden for bearer auth")
	}

	v.connectBtn.OnTapped()
	if !submitted {
		t.Fatalf("expected submit callback to fire, status=%q", v.statusLabel.Text)
	}
	if got.Profile.ESVersion != config.ESVersion9 {
		t.Errorf("ESVersion = %q, want 9.x", got.Profile.ESVersion)
	}
	if got.Profile.TLS.Mode != config.TLSModeInsecure {
		t.Errorf("TLS.Mode = %q, want insecure", got.Profile.TLS.Mode)
	}
	if got.Profile.Auth.SecretRef != "env:GLEET_TOKEN" {
		t.Errorf("SecretRef = %q, want env:GLEET_TOKEN", got.Profile.Auth.SecretRef)
	}
	if got.Secret != "" {
		t.Errorf("expected empty plaintext Secret for env ref, got %q", got.Secret)
	}
}

func TestConnectViewLoadsSavedProfile(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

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

	v := NewConnectView(store, nil)
	if v.hostEntry.Text != "http://localhost:9200" {
		t.Errorf("hostEntry = %q, want http://localhost:9200", v.hostEntry.Text)
	}
	if v.userEntry.Text != "elastic" {
		t.Errorf("userEntry = %q, want elastic", v.userEntry.Text)
	}
	if v.secretEntry.Text != "changeme" {
		t.Errorf("secretEntry = %q, want changeme", v.secretEntry.Text)
	}
	if !v.userEntry.Visible() || !v.secretEntry.Visible() {
		t.Error("expected username and secret fields visible for basic auth")
	}
}

func TestConnectViewMTLSVisibility(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	v := NewConnectView(nil, nil)
	v.tlsSelect.SetSelected(string(config.TLSModeCustomCA))
	if !v.caEntry.Visible() || v.certEntry.Visible() || v.keyEntry.Visible() {
		t.Error("expected only CA entry visible for custom_ca mode")
	}

	v.tlsSelect.SetSelected(string(config.TLSModeMTLS))
	if !v.caEntry.Visible() || !v.certEntry.Visible() || !v.keyEntry.Visible() {
		t.Error("expected CA, client cert, and client key visible for mtls mode")
	}
}
