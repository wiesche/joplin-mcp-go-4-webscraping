package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultAPIBaseURL = "http://127.0.0.1:41184"
	configFileName    = "config.json"
)

// Config stores optional runtime settings for the Joplin MCP server.
type Config struct {
	JoplinAppPath           string `json:"joplin_app_path,omitempty"`
	JoplinAPIToken          string `json:"joplin_api_token,omitempty"`
	JoplinAPITokenEncrypted string `json:"joplin_api_token_encrypted,omitempty"`
	JoplinSyncFolderPath    string `json:"joplin_sync_folder_path,omitempty"`
	JoplinAPIBaseURL        string `json:"joplin_api_base_url,omitempty"`
}

// Manager provides thread-safe config loading and persistence.
type Manager struct {
	path string
	mu   sync.Mutex
	cfg  Config
}

// DefaultPath returns the default config path.
func DefaultPath() string {
	if value := strings.TrimSpace(os.Getenv("JOPLIN_MCP_CONFIG")); value != "" {
		return value
	}
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || strings.TrimSpace(home) == "" {
			return configFileName
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "joplin-mcp-go-4-webscraping", configFileName)
}

// NewManager loads a config manager at path.
func NewManager(path string) (*Manager, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath()
	}
	manager := &Manager{path: path}
	if err := manager.Load(); err != nil {
		return nil, err
	}
	return manager, nil
}

// Path returns the config file path.
func (m *Manager) Path() string {
	return m.path
}

// Load refreshes config from disk.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.cfg = Config{JoplinAPIBaseURL: defaultAPIBaseURL}
			return nil
		}
		return fmt.Errorf("read config: %w", err)
	}
	if len(data) == 0 {
		m.cfg = Config{JoplinAPIBaseURL: defaultAPIBaseURL}
		return nil
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	if strings.TrimSpace(cfg.JoplinAPIBaseURL) == "" {
		cfg.JoplinAPIBaseURL = defaultAPIBaseURL
	}
	m.cfg = cfg
	return nil
}

// Get returns a snapshot of the loaded config.
func (m *Manager) Get() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := m.cfg
	if strings.TrimSpace(cfg.JoplinAPIBaseURL) == "" {
		cfg.JoplinAPIBaseURL = defaultAPIBaseURL
	}
	return cfg
}

// Update applies a mutation and saves config.
func (m *Manager) Update(fn func(*Config)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := m.cfg
	if strings.TrimSpace(cfg.JoplinAPIBaseURL) == "" {
		cfg.JoplinAPIBaseURL = defaultAPIBaseURL
	}
	fn(&cfg)
	if strings.TrimSpace(cfg.JoplinAPIBaseURL) == "" {
		cfg.JoplinAPIBaseURL = defaultAPIBaseURL
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if err := os.WriteFile(m.path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	m.cfg = cfg
	return nil
}

// Token returns the configured API token, preferring CLI-set encoded values.
func (c Config) Token() string {
	if strings.TrimSpace(c.JoplinAPITokenEncrypted) != "" {
		token, err := DecodeToken(c.JoplinAPITokenEncrypted)
		if err == nil && strings.TrimSpace(token) != "" {
			return token
		}
	}
	return strings.TrimSpace(c.JoplinAPIToken)
}

// EncodeToken obfuscates a token for CLI persistence.
func EncodeToken(token string) string {
	return base64.StdEncoding.EncodeToString([]byte(token))
}

// DecodeToken decodes a token stored by EncodeToken.
func DecodeToken(token string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return "", fmt.Errorf("decode token: %w", err)
	}
	return string(data), nil
}

// SetToken stores a token as an encoded CLI-set value.
func (m *Manager) SetToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("token is required")
	}
	return m.Update(func(cfg *Config) {
		cfg.JoplinAPITokenEncrypted = EncodeToken(token)
	})
}
