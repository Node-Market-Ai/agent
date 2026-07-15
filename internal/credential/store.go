package credential

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Store struct {
	dir string
}

type Credential struct {
	ServerURL string `json:"server_url"`
	AgentID   string `json:"agent_id"`
	APIKey    string `json:"api_key"`
}

func New() *Store {
	home, _ := os.UserHomeDir()
	return &Store{dir: filepath.Join(home, ".nodemarket")}
}

func (s *Store) path(serverURL string) string {
	return filepath.Join(s.dir, "credentials.json")
}

func (s *Store) Load(serverURL string) (*Credential, error) {
	data, err := os.ReadFile(s.path(serverURL))
	if err != nil {
		return nil, fmt.Errorf("no credentials found, run 'register' first")
	}

	var c Credential
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}
	if c.ServerURL != serverURL {
		return nil, fmt.Errorf("credentials for different server: %s", c.ServerURL)
	}
	return &c, nil
}

func (s *Store) Save(serverURL string, c Credential) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	if err := os.WriteFile(s.path(serverURL), data, 0600); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
