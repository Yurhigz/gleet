package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrProfileNotFound is returned when a requested profile does not exist.
var ErrProfileNotFound = errors.New("profile not found")

type profileFile struct {
	Profiles []Profile `json:"profiles"`
}

// Store manages reading and writing connection profiles on disk while delegating
// secrets to a SecretStore.
type Store struct {
	path    string
	secrets SecretStore
}

// NewStore creates a Store backed by the given JSON file path and SecretStore.
func NewStore(path string, secrets SecretStore) *Store {
	return &Store{
		path:    path,
		secrets: secrets,
	}
}

// DefaultConfigPath returns the OS-specific path for gleet's profiles.json.
func DefaultConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(base, "gleet", "profiles.json"), nil
}

// List returns all saved profiles sorted by name.
func (s *Store) List() ([]Profile, error) {
	pf, err := s.readFile()
	if err != nil {
		return nil, err
	}
	sort.Slice(pf.Profiles, func(i, j int) bool {
		return pf.Profiles[i].Name < pf.Profiles[j].Name
	})
	return pf.Profiles, nil
}

// Get returns a saved profile by name.
func (s *Store) Get(name string) (Profile, error) {
	pf, err := s.readFile()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range pf.Profiles {
		if p.Name == name {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("%w: %s", ErrProfileNotFound, name)
}

// Save validates and persists a profile. If secret is non-empty and the profile
// does not use an env: reference, the secret is stored in the SecretStore and
// never written to the JSON file.
func (s *Store) Save(p Profile, secret string) error {
	p.ApplyDefaults()
	if err := p.Validate(); err != nil {
		return err
	}

	if p.Auth.Type != AuthNone {
		if strings.HasPrefix(p.Auth.SecretRef, envPrefix) {
			// Environment variable references do not store anything in SecretStore.
		} else if secret != "" {
			if s.secrets == nil {
				return errors.New("secret store is required to save credentials")
			}
			if err := s.secrets.Set(p.Name, secret); err != nil {
				return fmt.Errorf("store secret: %w", err)
			}
			p.Auth.SecretRef = SecretRefForProfile(p.Name)
		} else if p.Auth.SecretRef == "" {
			return fmt.Errorf("secret or env: secret_ref is required for auth.type %s", p.Auth.Type)
		}
	} else {
		p.Auth.SecretRef = ""
		p.Auth.Username = ""
	}

	pf, err := s.readFile()
	if err != nil {
		return err
	}

	replaced := false
	for i := range pf.Profiles {
		if pf.Profiles[i].Name == p.Name {
			pf.Profiles[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		pf.Profiles = append(pf.Profiles, p)
	}

	return s.writeFile(pf)
}

// Delete removes a profile from disk and deletes any associated keyring secret.
func (s *Store) Delete(name string) error {
	pf, err := s.readFile()
	if err != nil {
		return err
	}

	filtered := make([]Profile, 0, len(pf.Profiles))
	var removed *Profile
	for i := range pf.Profiles {
		if pf.Profiles[i].Name == name {
			p := pf.Profiles[i]
			removed = &p
			continue
		}
		filtered = append(filtered, pf.Profiles[i])
	}

	if removed == nil {
		return fmt.Errorf("%w: %s", ErrProfileNotFound, name)
	}

	if strings.HasPrefix(removed.Auth.SecretRef, keyringPrefix) && s.secrets != nil {
		if err := s.secrets.Delete(name); err != nil && !errors.Is(err, ErrSecretNotFound) {
			return fmt.Errorf("delete secret: %w", err)
		}
	}

	pf.Profiles = filtered
	return s.writeFile(pf)
}

// ResolveProfileSecret returns the secret associated with a profile.
func (s *Store) ResolveProfileSecret(p Profile) (string, error) {
	if p.Auth.Type == AuthNone {
		return "", nil
	}
	return ResolveSecret(p.Auth.SecretRef, s.secrets)
}

func (s *Store) readFile() (profileFile, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return profileFile{}, nil
		}
		return profileFile{}, fmt.Errorf("read profiles file: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return profileFile{}, nil
	}

	var pf profileFile
	if err := json.Unmarshal(data, &pf); err != nil {
		return profileFile{}, fmt.Errorf("parse profiles file: %w", err)
	}
	return pf, nil
}

func (s *Store) writeFile(pf profileFile) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	data, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal profiles: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("write profiles file: %w", err)
	}
	return nil
}
