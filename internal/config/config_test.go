package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFlagOverridesNameAndURL(t *testing.T) {
	path := writeConfig(t, `
name: Arona
system_prompt: "Привет, {name}."
timeout: 15m
state_file: sessions/current.json
hermes:
  url: http://127.0.0.1:8642
  api_key: secret
`)
	flags, err := ParseArgs([]string{"--config", path, "--name", "Луна", "--hermes-url", "http://127.0.0.1:9"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(flags)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "Луна" {
		t.Fatalf("name %q", cfg.Name)
	}
	if cfg.HermesURL != "http://127.0.0.1:9" {
		t.Fatalf("url %q", cfg.HermesURL)
	}
	if cfg.SystemPrompt != "Привет, {name}." {
		t.Fatalf("system prompt changed: %q", cfg.SystemPrompt)
	}
	if cfg.Timeout != 15*time.Minute {
		t.Fatalf("timeout %s", cfg.Timeout)
	}
	if cfg.APIKey != "secret" {
		t.Fatalf("api key %q", cfg.APIKey)
	}
	if Instructions(cfg.SystemPrompt, cfg.Name) != "Привет, Луна." {
		t.Fatalf("instructions %q", Instructions(cfg.SystemPrompt, cfg.Name))
	}
}

func TestYAMLOnlySettingsAreNotFlags(t *testing.T) {
	for _, args := range [][]string{
		{"--timeout", "1s"},
		{"--system-prompt", "other"},
		{"--api-key", "nope"},
		{"--state-file", "x"},
		{"--log-dir", "logs"},
	} {
		_, err := ParseArgs(args, io.Discard)
		if err == nil {
			t.Fatalf("%v was accepted", args)
		}
		if !strings.Contains(err.Error(), "not defined") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestInstructionsAppendsName(t *testing.T) {
	if got := Instructions("Будь краткой.", "Арона"); got != "Будь краткой.\nТебя зовут Арона." {
		t.Fatalf("%q", got)
	}
	if got := Instructions("", "Арона"); got != "Тебя зовут Арона." {
		t.Fatalf("%q", got)
	}
	if got := Instructions("Ты {name}, и снова {name}.", "Луна"); got != "Ты Луна, и снова Луна." {
		t.Fatalf("%q", got)
	}
}

func TestDebugFlagOverridesYAML(t *testing.T) {
	path := writeConfig(t, `
name: Arona
debug: false
log_dir: ~/.local/state/arona/logs
hermes:
  url: http://127.0.0.1:8642
  api_key: secret
`)
	cfg, err := Load(Flags{ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Debug {
		t.Fatal("debug enabled from yaml false")
	}
	flags, err := ParseArgs([]string{"--config", path, "--debug"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(flags)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Debug {
		t.Fatal("--debug did not enable debug mode")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogDir != filepath.Join(home, ".local/state/arona/logs") {
		t.Fatalf("log dir %q", cfg.LogDir)
	}
}

func TestDebugFromYAML(t *testing.T) {
	path := writeConfig(t, `
name: Arona
debug: true
hermes:
  url: http://127.0.0.1:8642
  api_key: secret
`)
	cfg, err := Load(Flags{ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Debug {
		t.Fatal("debug: true was not loaded")
	}
}

func TestGUIFlagParsed(t *testing.T) {
	flags, err := ParseArgs([]string{"--gui"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !flags.GUI {
		t.Fatal("--gui not parsed")
	}
}

func TestAvatarPathsSkippedWithoutGUI(t *testing.T) {
	cfg := Config{Avatar: Avatar{Idle: "/nope.png"}}
	if err := AvatarPaths(cfg, false); err != nil {
		t.Fatal(err)
	}
}

func TestAvatarPathsRequireFilesWithGUI(t *testing.T) {
	dir := t.TempDir()
	idle := filepath.Join(dir, "idle.png")
	if err := os.WriteFile(idle, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Avatar: Avatar{Idle: idle}}
	if err := AvatarPaths(cfg, true); err == nil {
		t.Fatal("expected missing thinking/speaking/error")
	}
}

func TestStateFileExpandsHome(t *testing.T) {
	path := writeConfig(t, `
name: Arona
timeout: 1s
state_file: ~/.local/state/arona/session.json
hermes:
  url: http://127.0.0.1:8642/
  api_key: secret
`)
	cfg, err := Load(Flags{ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".local/state/arona/session.json")
	if cfg.StateFile != want {
		t.Fatalf("state file %q", cfg.StateFile)
	}
	if cfg.HermesURL != "http://127.0.0.1:8642" {
		t.Fatalf("url %q", cfg.HermesURL)
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
