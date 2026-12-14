// Package config resolves base URLs, tokens, and the token file.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultBaseURL matches the registry dev server default port.
const DefaultBaseURL = "http://127.0.0.1:18714"

// Token sources reported by LoadToken.
const (
	SourceFlag = "flag"
	SourceEnv  = "env"
	SourceFile = "file"
)

// RegistryBase resolves flag > REGISTRY_BASE_URL > default.
func RegistryBase(flag string) string {
	if flag != "" {
		return strings.TrimSuffix(flag, "/")
	}
	if env := strings.TrimSpace(os.Getenv("REGISTRY_BASE_URL")); env != "" {
		return strings.TrimSuffix(env, "/")
	}
	return DefaultBaseURL
}

// DeliveryBase resolves flag > DELIVERY_BASE_URL > REGISTRY_BASE_URL > default.
// Delivery is served by the same worker as the API, so the registry base is
// the natural fallback.
func DeliveryBase(flag string) string {
	if flag != "" {
		return strings.TrimSuffix(flag, "/")
	}
	if env := strings.TrimSpace(os.Getenv("DELIVERY_BASE_URL")); env != "" {
		return strings.TrimSuffix(env, "/")
	}
	return RegistryBase("")
}

// TokenPath is ~/.config/skillgen/token, honoring XDG_CONFIG_HOME.
func TokenPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolving home directory: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "skillgen", "token"), nil
}

// LoadToken resolves flag > SKILLGEN_TOKEN env > token file.
// It returns an empty token and source when none is set.
func LoadToken(flag string) (token, source string, err error) {
	if strings.TrimSpace(flag) != "" {
		return strings.TrimSpace(flag), SourceFlag, nil
	}
	if env := strings.TrimSpace(os.Getenv("SKILLGEN_TOKEN")); env != "" {
		return env, SourceEnv, nil
	}
	path, err := TokenPath()
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", nil
		}
		return "", "", fmt.Errorf("reading token file: %w", err)
	}
	if token := strings.TrimSpace(string(raw)); token != "" {
		return token, SourceFile, nil
	}
	return "", "", nil
}

// SaveToken writes the token file with mode 0600, creating parents as 0700.
func SaveToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("token is empty")
	}
	path, err := TokenPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating token directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return fmt.Errorf("writing token file: %w", err)
	}
	return nil
}

// DeleteToken removes the token file; a missing file is not an error.
func DeleteToken() error {
	path, err := TokenPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing token file: %w", err)
	}
	return nil
}
