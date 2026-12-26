package avatar

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
)

// Paths are expanded filesystem locations for the four turn frames.
type Paths struct {
	Idle     string
	Thinking string
	Speaking string
	Error    string
}

func (p Paths) pathFor(state turn.State) string {
	switch state.Frame() {
	case turn.Idle:
		return p.Idle
	case turn.Thinking:
		return p.Thinking
	case turn.Speaking:
		return p.Speaking
	case turn.Error:
		return p.Error
	default:
		return p.Idle
	}
}

// Validate checks that every frame file exists.
func (p Paths) Validate() error {
	checks := []struct {
		label string
		path  string
	}{
		{"idle", p.Idle},
		{"thinking", p.Thinking},
		{"speaking", p.Speaking},
		{"error", p.Error},
	}
	var missing []string
	for _, c := range checks {
		if strings.TrimSpace(c.path) == "" {
			missing = append(missing, c.label+" не задан")
			continue
		}
		if _, err := os.Stat(c.path); err != nil {
			if os.IsNotExist(err) {
				missing = append(missing, fmt.Sprintf("%s: нет файла %s", c.label, c.path))
				continue
			}
			return fmt.Errorf("%s: %w", c.label, err)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("avatar: %s", strings.Join(missing, "; "))
	}
	return nil
}

// ParsePaths expands ~ and returns paths. Empty yaml fields stay empty.
func ParsePaths(idle, thinking, speaking, errPath string, expand func(string) (string, error)) (Paths, error) {
	var out Paths
	var err error
	expandOne := func(raw string) (string, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return "", nil
		}
		return expand(raw)
	}
	if out.Idle, err = expandOne(idle); err != nil {
		return Paths{}, fmt.Errorf("avatar.idle: %w", err)
	}
	if out.Thinking, err = expandOne(thinking); err != nil {
		return Paths{}, fmt.Errorf("avatar.thinking: %w", err)
	}
	if out.Speaking, err = expandOne(speaking); err != nil {
		return Paths{}, fmt.Errorf("avatar.speaking: %w", err)
	}
	if out.Error, err = expandOne(errPath); err != nil {
		return Paths{}, fmt.Errorf("avatar.error: %w", err)
	}
	return out, nil
}

// Basename is for tests and logging.
func (p Paths) Basename(state turn.State) string {
	return filepath.Base(p.pathFor(state))
}