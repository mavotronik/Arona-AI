package log

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestColorAndDayRotation(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 12, 5, 1, 0, time.Local)
	logger, err := OpenAt(dir, false, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("старт")
	logger.Debug("инструмент")
	logger.Warning("пауза")
	logger.Error("сбой")
	logger.Dialog("Вы: не должно попасть")
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}

	day := filepath.Join(dir, "2026-12-21.log")
	raw, err := os.ReadFile(day)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		green + "2026-12-21 12:05:01 INFO старт" + reset,
		blue + "2026-12-21 12:05:01 DEBUG инструмент" + reset,
		orange + "2026-12-21 12:05:01 WARNING пауза" + reset,
		red + "2026-12-21 12:05:01 ERROR сбой" + reset,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "dialog-2026-12-21.log")); !os.IsNotExist(err) {
		t.Fatal("dialog file created outside debug mode")
	}

	now = now.Add(24 * time.Hour)
	logger, err = OpenAt(dir, true, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("новый день")
	now = now.Add(24 * time.Hour)
	logger.Info("ещё день")
	logger.Dialog("Вы: привет")
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	later, err := os.ReadFile(filepath.Join(dir, "2026-12-23.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(later), "INFO ещё день") {
		t.Fatalf("rotated day %q", later)
	}
	next, err := os.ReadFile(filepath.Join(dir, "2026-12-22.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(next), "INFO новый день") {
		t.Fatalf("next day %q", next)
	}
	old, err := os.ReadFile(day)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(old), "новый день") {
		t.Fatal("new day mixed into the previous file")
	}
	dialog, err := os.ReadFile(filepath.Join(dir, "dialog-2026-12-23.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dialog), "Вы: привет") {
		t.Fatalf("dialog %q", dialog)
	}
}
