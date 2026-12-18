package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// State is the client's pointer at the current Hermes session.
type State struct {
	SessionID string `json:"session_id"`
}

// Load reads the session pointer. A missing file is an empty state.
func Load(path string) (State, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, fmt.Errorf("сессия: %w", err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, fmt.Errorf("сессия: %w", err)
	}
	return state, nil
}

// Save replaces the stored session id. The previous id is not kept in the file.
func Save(path string, state State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("сессия: %w", err)
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("сессия: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("сессия: %w", err)
	}
	return nil
}
