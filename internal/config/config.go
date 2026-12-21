package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flag"

	"gopkg.in/yaml.v3"
)

// Config is the running configuration: yaml values with flag overrides applied.
type Config struct {
	Name         string
	SystemPrompt string
	Timeout      time.Duration
	StateFile    string
	HermesURL    string
	APIKey       string
	LogDir       string
	Debug        bool
}

// Flags are the command-line overrides. SystemPrompt and Timeout are not flags.
type Flags struct {
	ConfigPath string
	Name       string
	HermesURL  string
	NewSession bool
	Debug      bool
}

type fileConfig struct {
	Name         string `yaml:"name"`
	SystemPrompt string `yaml:"system_prompt"`
	Timeout      string `yaml:"timeout"`
	StateFile    string `yaml:"state_file"`
	LogDir       string `yaml:"log_dir"`
	Debug        bool   `yaml:"debug"`
	Hermes       struct {
		URL    string `yaml:"url"`
		APIKey string `yaml:"api_key"`
	} `yaml:"hermes"`
}

// ParseArgs reads arona flags. --system-prompt and --timeout are rejected.
func ParseArgs(args []string, errOut io.Writer) (Flags, error) {
	fs := flag.NewFlagSet("arona", flag.ContinueOnError)
	fs.SetOutput(errOut)
	var f Flags
	fs.StringVar(&f.ConfigPath, "config", "config.yaml", "путь к config.yaml")
	fs.StringVar(&f.Name, "name", "", "имя компаньона, перекрывает yaml")
	fs.StringVar(&f.HermesURL, "hermes-url", "", "базовый URL Hermes, перекрывает yaml")
	fs.BoolVar(&f.NewSession, "new", false, "начать новую сессию")
	fs.BoolVar(&f.Debug, "debug", false, "дебаг-режим, перекрывает yaml")
	if err := fs.Parse(args); err != nil {
		return Flags{}, err
	}
	return f, nil
}

// Load reads config.yaml and applies flag overrides for name and hermes.url.
func Load(flags Flags) (Config, error) {
	raw, err := os.ReadFile(flags.ConfigPath)
	if err != nil {
		return Config{}, fmt.Errorf("не удалось прочитать %s: %w", flags.ConfigPath, err)
	}
	var file fileConfig
	if err := yaml.Unmarshal(raw, &file); err != nil {
		return Config{}, fmt.Errorf("не удалось разобрать %s: %w", flags.ConfigPath, err)
	}

	cfg := Config{
		Name:         strings.TrimSpace(file.Name),
		SystemPrompt: file.SystemPrompt,
		HermesURL:    strings.TrimRight(strings.TrimSpace(file.Hermes.URL), "/"),
		APIKey:       strings.TrimSpace(file.Hermes.APIKey),
		StateFile:    strings.TrimSpace(file.StateFile),
		LogDir:       strings.TrimSpace(file.LogDir),
		Debug:        file.Debug,
	}
	if flags.Debug {
		cfg.Debug = true
	}
	if flags.Name != "" {
		cfg.Name = strings.TrimSpace(flags.Name)
	}
	if flags.HermesURL != "" {
		cfg.HermesURL = strings.TrimRight(strings.TrimSpace(flags.HermesURL), "/")
	}
	if cfg.Name == "" {
		return Config{}, fmt.Errorf("не задано имя")
	}
	if cfg.HermesURL == "" {
		return Config{}, fmt.Errorf("не задан адрес Hermes")
	}
	if !strings.HasPrefix(cfg.HermesURL, "http://") && !strings.HasPrefix(cfg.HermesURL, "https://") {
		return Config{}, fmt.Errorf("адрес Hermes должен начинаться с http:// или https://")
	}
	if cfg.APIKey == "" {
		return Config{}, fmt.Errorf("не задан ключ API Hermes")
	}
	timeout := strings.TrimSpace(file.Timeout)
	if timeout == "" {
		timeout = "15m"
	}
	d, err := time.ParseDuration(timeout)
	if err != nil {
		return Config{}, fmt.Errorf("timeout: %w", err)
	}
	if d <= 0 {
		return Config{}, fmt.Errorf("timeout должен быть больше нуля")
	}
	cfg.Timeout = d
	if cfg.StateFile == "" {
		cfg.StateFile = "~/.local/state/arona/session.json"
	}
	expanded, err := expandHome(cfg.StateFile)
	if err != nil {
		return Config{}, err
	}
	cfg.StateFile = expanded
	if cfg.LogDir == "" {
		cfg.LogDir = "~/.local/state/arona/logs"
	}
	logDir, err := expandHome(cfg.LogDir)
	if err != nil {
		return Config{}, err
	}
	cfg.LogDir = logDir
	return cfg, nil
}

// Instructions is the text sent to Hermes on every turn.
// {name} is replaced with the resolved name. Without the placeholder, the name is appended.
func Instructions(systemPrompt, name string) string {
	if strings.Contains(systemPrompt, "{name}") {
		return strings.ReplaceAll(systemPrompt, "{name}", name)
	}
	line := "Тебя зовут " + name + "."
	prompt := strings.TrimRight(systemPrompt, "\n")
	if strings.TrimSpace(prompt) == "" {
		return line
	}
	return prompt + "\n" + line
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("домашний каталог: %w", err)
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}
