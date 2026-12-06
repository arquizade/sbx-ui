// Package settings persists user preferences for the sbx UI.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	DefaultBinary         = "sbx"
	DefaultTimeoutSeconds = 15
	minTimeoutSeconds     = 1
	maxTimeoutSeconds     = 300
)

// Settings are the knobs the UI exposes. They are deliberately small: anything
// else can be derived from the sbx CLI.
type Settings struct {
	Binary         string `json:"binary"`
	Cloud          bool   `json:"cloud"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// Default returns the settings used before the user saves any.
func Default() Settings {
	return Settings{Binary: DefaultBinary, TimeoutSeconds: DefaultTimeoutSeconds}
}

// Validate normalises empty values and rejects values the UI cannot honour.
func (s Settings) Validate() (Settings, error) {
	out := s
	out.Binary = strings.TrimSpace(out.Binary)
	if out.Binary == "" {
		out.Binary = DefaultBinary
	}
	if out.TimeoutSeconds == 0 {
		out.TimeoutSeconds = DefaultTimeoutSeconds
	}
	if out.TimeoutSeconds < minTimeoutSeconds || out.TimeoutSeconds > maxTimeoutSeconds {
		return Settings{}, fmt.Errorf("timeoutSeconds must be between %d and %d", minTimeoutSeconds, maxTimeoutSeconds)
	}
	return out, nil
}

type tempFile interface {
	io.Writer
	Name() string
	Close() error
}

// Store reads and writes settings from a single JSON file.
type Store struct {
	path       string
	mu         sync.Mutex
	createTemp func(dir, pattern string) (tempFile, error)
	marshal    func(Settings) ([]byte, error)
}

func createTempFile(dir, pattern string) (tempFile, error) {
	return os.CreateTemp(dir, pattern)
}

func marshalSettings(st Settings) ([]byte, error) {
	return json.MarshalIndent(st, "", "  ")
}

// Open prepares a store rooted at dir, creating the directory if needed.
func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("settings: empty directory")
	}
	// 0750: only the owning user (and group) needs to reach the settings file.
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create settings directory: %w", err)
	}
	return &Store{
		path:       filepath.Join(dir, "settings.json"),
		createTemp: createTempFile,
		marshal:    marshalSettings,
	}, nil
}

// Path is the settings file location, shown in the UI so users can edit it by hand.
func (s *Store) Path() string { return s.path }

// Load returns the persisted settings, or defaults when nothing is saved yet.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Store) load() (Settings, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	var st Settings
	if err := json.Unmarshal(data, &st); err != nil {
		return Settings{}, fmt.Errorf("parse settings %s: %w", s.path, err)
	}
	return st.Validate()
}

// Save validates then atomically replaces the settings file, so a crash mid-write
// cannot leave a truncated config behind.
func (s *Store) Save(st Settings) error {
	st, err := st.Validate()
	if err != nil {
		return err
	}
	data, err := s.marshal(st)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()

	tmp, err := s.createTemp(filepath.Dir(s.path), "settings-*.json")
	if err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return fmt.Errorf("write settings: %w (close: %v)", err, closeErr)
		}
		return fmt.Errorf("write settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	// CreateTemp uses 0600, and Rename preserves that mode, so the settings
	// file is never group- or world-readable.
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
