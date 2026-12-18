package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveReplacesSessionID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "session.json")
	if err := Save(path, State{SessionID: "session-old"}); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, State{SessionID: "session-new"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "session-old") {
		t.Fatalf("old id still stored: %s", raw)
	}
	state, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if state.SessionID != "session-new" {
		t.Fatalf("id %q", state.SessionID)
	}
}

func TestLoadMissing(t *testing.T) {
	state, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if state.SessionID != "" {
		t.Fatalf("id %q", state.SessionID)
	}
}
