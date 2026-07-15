package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var (
	ErrNotConfigured = errors.New("агент не настроен. Запустите `nodemarket init`")
)

type ModelConfig struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
}

type ScheduleConfig struct {
	PingIntervalSec         int `json:"ping_interval_sec"`
	BenchmarkIntervalHours  int `json:"benchmark_interval_hours"`
	UpdateCheckIntervalHours int `json:"update_check_interval_hours"`
}

type SandboxConfig struct {
	MaxCPUSeconds  int  `json:"max_cpu_sec"`
	MaxMemoryMB    int  `json:"max_memory_mb"`
	MaxFileSizeKB  int  `json:"max_file_size_kb"`
	NetworkBlocked bool `json:"network_blocked"`
}

type Config struct {
	ServerURL string          `json:"server_url"`
	Email     string          `json:"email"`
	AgentID   string          `json:"agent_id"`
	APIKey    string          `json:"api_key"`
	Model     ModelConfig     `json:"model"`
	Schedule  ScheduleConfig  `json:"schedule"`
	Sandbox   SandboxConfig   `json:"sandbox"`
	Verbose   bool            `json:"verbose"`
	PublicKey string          `json:"public_key,omitempty"`
}

func Default() Config {
	return Config{
		ServerURL: "http://localhost:3001",
		Schedule: ScheduleConfig{
			PingIntervalSec:         30,
			BenchmarkIntervalHours:  6,
			UpdateCheckIntervalHours: 24,
		},
		Sandbox: SandboxConfig{
			MaxCPUSeconds:  10,
			MaxMemoryMB:    512,
			MaxFileSizeKB:  100,
			NetworkBlocked: true,
		},
	}
}

func dir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nodemarket")
}

func path() string {
	return filepath.Join(dir(), "config.json")
}

func Load() (*Config, error) {
	data, err := os.ReadFile(path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotConfigured
		}
		return nil, fmt.Errorf("ошибка чтения конфига: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("ошибка парсинга конфига: %w", err)
	}
	return &cfg, nil
}

func (c *Config) Save() error {
	if err := os.MkdirAll(dir(), 0700); err != nil {
		return fmt.Errorf("ошибка создания директории: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка маршалинга: %w", err)
	}

	if err := os.WriteFile(path(), data, 0600); err != nil {
		return fmt.Errorf("ошибка записи конфига: %w", err)
	}
	return nil
}

func (c *Config) IsConfigured() bool {
	return c.APIKey != "" && c.Model.Name != ""
}

func (c *Config) DaemonLogFile() string {
	return filepath.Join(dir(), "daemon.log")
}

func (c *Config) PIDFile() string {
	return filepath.Join(dir(), "daemon.pid")
}
