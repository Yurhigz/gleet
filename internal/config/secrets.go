package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	envPrefix     = "env:"
	keyringPrefix = "keyring:"
)

// ErrSecretNotFound is returned when a secret reference cannot be resolved.
var ErrSecretNotFound = errors.New("secret not found")

// SecretStore abstracts secret persistence (OS keyring, in-memory test store, etc.).
type SecretStore interface {
	Set(key, value string) error
	Get(key string) (string, error)
	Delete(key string) error
}

// SecretRefForProfile returns the canonical keyring reference for a profile name.
func SecretRefForProfile(profileName string) string {
	return keyringPrefix + profileName
}

// ResolveSecret retrieves a secret from either an environment variable (env:VAR)
// or the provided SecretStore (keyring:<key>).
func ResolveSecret(ref string, store SecretStore) (string, error) {
	if ref == "" {
		return "", nil
	}

	if strings.HasPrefix(ref, envPrefix) {
		varName := strings.TrimPrefix(ref, envPrefix)
		if varName == "" {
			return "", errors.New("empty environment variable name in secret_ref")
		}
		val, ok := os.LookupEnv(varName)
		if !ok || val == "" {
			return "", fmt.Errorf("%w: environment variable %s is not set", ErrSecretNotFound, varName)
		}
		return val, nil
	}

	if strings.HasPrefix(ref, keyringPrefix) {
		if store == nil {
			return "", errors.New("secret store is required to resolve keyring reference")
		}
		key := strings.TrimPrefix(ref, keyringPrefix)
		val, err := store.Get(key)
		if err != nil {
			return "", err
		}
		return val, nil
	}

	return "", fmt.Errorf("unsupported secret_ref format %q: expected env:<VAR> or keyring:<KEY>", ref)
}
