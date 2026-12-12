package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type memorySecretStore struct {
	items map[string]string
}

func newMemorySecretStore() *memorySecretStore {
	return &memorySecretStore{items: make(map[string]string)}
}

func (m *memorySecretStore) Set(key, value string) error {
	m.items[key] = value
	return nil
}

func (m *memorySecretStore) Get(key string) (string, error) {
	v, ok := m.items[key]
	if !ok {
		return "", ErrSecretNotFound
	}
	return v, nil
}

func (m *memorySecretStore) Delete(key string) error {
	if _, ok := m.items[key]; !ok {
		return ErrSecretNotFound
	}
	delete(m.items, key)
	return nil
}

func TestProfileValidation(t *testing.T) {
	tests := []struct {
		name    string
		profile Profile
		wantErr bool
	}{
		{
			name: "valid ES8 system TLS bearer",
			profile: Profile{
				Name:      "prod-es8",
				Host:      "https://es.example.com:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeSystem},
				Auth:      AuthConfig{Type: AuthBearer},
			},
		},
		{
			name: "valid ES9 mTLS basic",
			profile: Profile{
				Name:      "local-es9",
				Host:      "https://localhost:9200",
				ESVersion: ESVersion9,
				TLS: TLSConfig{
					Mode:     TLSModeMTLS,
					CAPath:   "/certs/ca.crt",
					CertPath: "/certs/client.crt",
					KeyPath:  "/certs/client.key",
				},
				Auth: AuthConfig{
					Type:     AuthBasic,
					Username: "elastic",
				},
			},
		},
		{
			name: "missing name",
			profile: Profile{
				Host:      "https://localhost:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeInsecure},
				Auth:      AuthConfig{Type: AuthNone},
			},
			wantErr: true,
		},
		{
			name: "invalid host scheme",
			profile: Profile{
				Name:      "bad-scheme",
				Host:      "ftp://localhost:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeSystem},
				Auth:      AuthConfig{Type: AuthNone},
			},
			wantErr: true,
		},
		{
			name: "unsupported ES version",
			profile: Profile{
				Name:      "es7",
				Host:      "https://localhost:9200",
				ESVersion: ESVersion("7.x"),
				TLS:       TLSConfig{Mode: TLSModeSystem},
				Auth:      AuthConfig{Type: AuthNone},
			},
			wantErr: true,
		},
		{
			name: "custom_ca without ca_path",
			profile: Profile{
				Name:      "missing-ca",
				Host:      "https://localhost:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeCustomCA},
				Auth:      AuthConfig{Type: AuthNone},
			},
			wantErr: true,
		},
		{
			name: "mtls without key_path",
			profile: Profile{
				Name:      "missing-key",
				Host:      "https://localhost:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeMTLS, CertPath: "/certs/client.crt"},
				Auth:      AuthConfig{Type: AuthNone},
			},
			wantErr: true,
		},
		{
			name: "basic auth without username",
			profile: Profile{
				Name:      "missing-user",
				Host:      "https://localhost:9200",
				ESVersion: ESVersion8,
				TLS:       TLSConfig{Mode: TLSModeSystem},
				Auth:      AuthConfig{Type: AuthBasic},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.profile.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestStoreSaveGetDeleteAndNoCleartextSecret(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.json")
	secrets := newMemorySecretStore()
	store := NewStore(path, secrets)

	const secretValue = "super-secret-bearer-token-123"

	p := Profile{
		Name:      "docker-es8",
		Host:      "https://localhost:9200",
		ESVersion: ESVersion8,
		TLS:       TLSConfig{Mode: TLSModeInsecure},
		Auth:      AuthConfig{Type: AuthBearer},
	}

	if err := store.Save(p, secretValue); err != nil {
		t.Fatalf("Save() failed: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() failed: %v", err)
	}
	if strings.Contains(string(raw), secretValue) {
		t.Fatalf("profiles.json contains secret in cleartext:\n%s", string(raw))
	}

	got, err := store.Get("docker-es8")
	if err != nil {
		t.Fatalf("Get() failed: %v", err)
	}
	if got.PollingIntervalSeconds != DefaultPollingIntervalSeconds {
		t.Errorf("PollingIntervalSeconds = %d, want %d", got.PollingIntervalSeconds, DefaultPollingIntervalSeconds)
	}
	if got.ActiveThresholdSeconds != DefaultActiveThresholdSeconds {
		t.Errorf("ActiveThresholdSeconds = %d, want %d", got.ActiveThresholdSeconds, DefaultActiveThresholdSeconds)
	}
	if got.Auth.SecretRef != "keyring:docker-es8" {
		t.Errorf("SecretRef = %q, want %q", got.Auth.SecretRef, "keyring:docker-es8")
	}

	resolved, err := store.ResolveProfileSecret(got)
	if err != nil {
		t.Fatalf("ResolveProfileSecret() failed: %v", err)
	}
	if resolved != secretValue {
		t.Errorf("resolved secret = %q, want %q", resolved, secretValue)
	}

	list, err := store.List()
	if err != nil {
		t.Fatalf("List() failed: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len(List()) = %d, want 1", len(list))
	}

	if err := store.Delete("docker-es8"); err != nil {
		t.Fatalf("Delete() failed: %v", err)
	}
	if _, err := store.Get("docker-es8"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("expected ErrProfileNotFound after Delete, got %v", err)
	}
	if _, err := secrets.Get("docker-es8"); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected secret to be deleted from SecretStore, got %v", err)
	}
}

func TestResolveSecretEnv(t *testing.T) {
	t.Setenv("GLEET_TEST_TOKEN", "env-token-xyz")

	got, err := ResolveSecret("env:GLEET_TEST_TOKEN", nil)
	if err != nil {
		t.Fatalf("ResolveSecret() failed: %v", err)
	}
	if got != "env-token-xyz" {
		t.Errorf("got %q, want %q", got, "env-token-xyz")
	}

	if _, err := ResolveSecret("env:GLEET_MISSING_VAR", nil); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected ErrSecretNotFound, got %v", err)
	}

	if _, err := ResolveSecret("plaintext:bad", nil); err == nil {
		t.Fatal("expected error for unsupported secret_ref format")
	}
}
