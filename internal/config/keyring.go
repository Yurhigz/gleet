package config

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const defaultKeyringService = "gleet"

// KeyringSecretStore persists credentials in the operating system's native
// secret store (Windows Credential Manager, macOS Keychain, Linux Secret Service).
type KeyringSecretStore struct {
	service string
}

// NewKeyringSecretStore returns a SecretStore backed by the OS keyring.
func NewKeyringSecretStore() *KeyringSecretStore {
	return &KeyringSecretStore{service: defaultKeyringService}
}

func (k *KeyringSecretStore) Set(key, value string) error {
	return keyring.Set(k.service, key, value)
}

func (k *KeyringSecretStore) Get(key string) (string, error) {
	val, err := keyring.Get(k.service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	return val, err
}

func (k *KeyringSecretStore) Delete(key string) error {
	err := keyring.Delete(k.service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrSecretNotFound
	}
	return err
}
