package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// FileStore persists tokens and client registrations as 0600 JSON files under
// $XDG_CONFIG_HOME/mcp (default ~/.config/mcp). This matches the storage model
// of gh/aws/gcloud and keeps the binary CGO-free (no keychain linkage).
type FileStore struct {
	base string
}

// NewFileStore returns a FileStore rooted at the standard config dir.
func NewFileStore() (*FileStore, error) {
	base, err := configDir()
	if err != nil {
		return nil, err
	}
	return &FileStore{base: base}, nil
}

func configDir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "mcp"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "mcp"), nil
}

func (s *FileStore) tokenPath(resource string) string {
	return filepath.Join(s.base, "tokens", hashKey(resource)+".json")
}

func (s *FileStore) LoadToken(resource string) (*Token, error) {
	var t Token
	if err := readJSON(s.tokenPath(resource), &t); err != nil {
		return nil, ignoreNotExist(err)
	}
	return &t, nil
}

func (s *FileStore) SaveToken(t *Token) error {
	return writeJSON(s.tokenPath(t.Resource), t)
}

func (s *FileStore) DeleteToken(resource string) error {
	return ignoreNotExist(os.Remove(s.tokenPath(resource)))
}

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// writeJSON writes v atomically with 0600 perms (0700 dir).
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func ignoreNotExist(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
