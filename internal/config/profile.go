package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ESVersion represents the supported Elasticsearch major version family.
type ESVersion string

const (
	ESVersion8 ESVersion = "8.x"
	ESVersion9 ESVersion = "9.x"
)

// TLSMode defines how TLS certificates are verified for an Elasticsearch host.
type TLSMode string

const (
	TLSModeSystem   TLSMode = "system"
	TLSModeCustomCA TLSMode = "custom_ca"
	TLSModeMTLS     TLSMode = "mtls"
	TLSModeInsecure TLSMode = "insecure"
)

// AuthType defines the authentication mechanism sent to Elasticsearch.
type AuthType string

const (
	AuthNone   AuthType = "none"
	AuthBearer AuthType = "bearer"
	AuthAPIKey AuthType = "api_key"
	AuthBasic  AuthType = "basic"
)

const (
	DefaultPollingIntervalSeconds = 300  // 5 minutes
	DefaultActiveThresholdSeconds = 3600 // 1 hour
)

// TLSConfig holds non-sensitive TLS verification settings.
type TLSConfig struct {
	Mode     TLSMode `json:"mode"`
	CAPath   string  `json:"ca_path,omitempty"`
	CertPath string  `json:"cert_path,omitempty"`
	KeyPath  string  `json:"key_path,omitempty"`
}

// AuthConfig holds authentication metadata without storing secrets in cleartext.
type AuthConfig struct {
	Type      AuthType `json:"type"`
	Username  string   `json:"username,omitempty"`
	SecretRef string   `json:"secret_ref,omitempty"`
}

// Profile represents a saved Elasticsearch connection configuration.
type Profile struct {
	Name                   string     `json:"name"`
	Host                   string     `json:"host"`
	ESVersion              ESVersion  `json:"es_version"`
	TLS                    TLSConfig  `json:"tls"`
	Auth                   AuthConfig `json:"auth"`
	PollingIntervalSeconds int        `json:"polling_interval_seconds"`
	ActiveThresholdSeconds int        `json:"active_threshold_seconds"`
}

// ApplyDefaults populates default polling and active threshold values when unset.
func (p *Profile) ApplyDefaults() {
	if p.PollingIntervalSeconds <= 0 {
		p.PollingIntervalSeconds = DefaultPollingIntervalSeconds
	}
	if p.ActiveThresholdSeconds <= 0 {
		p.ActiveThresholdSeconds = DefaultActiveThresholdSeconds
	}
	if p.TLS.Mode == "" {
		p.TLS.Mode = TLSModeSystem
	}
	if p.Auth.Type == "" {
		p.Auth.Type = AuthNone
	}
}

// Validate checks that all required profile fields are present and coherent.
func (p Profile) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("profile name is required")
	}

	parsed, err := url.Parse(strings.TrimSpace(p.Host))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("invalid host URL %q", p.Host)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported host scheme %q: must be http or https", parsed.Scheme)
	}

	switch p.ESVersion {
	case ESVersion8, ESVersion9:
	default:
		return fmt.Errorf("unsupported es_version %q: must be 8.x or 9.x", p.ESVersion)
	}

	if err := p.TLS.validate(); err != nil {
		return err
	}
	if err := p.Auth.validate(); err != nil {
		return err
	}

	if p.PollingIntervalSeconds < 0 {
		return errors.New("polling_interval_seconds cannot be negative")
	}
	if p.ActiveThresholdSeconds < 0 {
		return errors.New("active_threshold_seconds cannot be negative")
	}

	return nil
}

func (t TLSConfig) validate() error {
	switch t.Mode {
	case TLSModeSystem, TLSModeInsecure:
		return nil
	case TLSModeCustomCA:
		if strings.TrimSpace(t.CAPath) == "" {
			return errors.New("ca_path is required when tls.mode is custom_ca")
		}
		return nil
	case TLSModeMTLS:
		if strings.TrimSpace(t.CertPath) == "" || strings.TrimSpace(t.KeyPath) == "" {
			return errors.New("cert_path and key_path are required when tls.mode is mtls")
		}
		return nil
	default:
		return fmt.Errorf("unsupported tls.mode %q", t.Mode)
	}
}

func (a AuthConfig) validate() error {
	switch a.Type {
	case AuthNone:
		return nil
	case AuthBearer, AuthAPIKey:
		return nil
	case AuthBasic:
		if strings.TrimSpace(a.Username) == "" {
			return errors.New("username is required when auth.type is basic")
		}
		return nil
	default:
		return fmt.Errorf("unsupported auth.type %q", a.Type)
	}
}
