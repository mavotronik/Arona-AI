package avatar

import (
	"os"
	"path/filepath"
	"testing"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
)

func TestHubSetNotifies(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, dir, "idle.png")
	writePNG(t, dir, "think.png")
	paths := Paths{
		Idle:     filepath.Join(dir, "idle.png"),
		Thinking: filepath.Join(dir, "think.png"),
		Speaking: filepath.Join(dir, "idle.png"),
		Error:    filepath.Join(dir, "idle.png"),
	}
	hub := NewHub(paths)
	var seen []turn.State
	hub.SetEmitter(func(s turn.State) {
		seen = append(seen, s)
	})
	hub.Set(turn.Thinking)
	if got := hub.State(); got != turn.Thinking {
		t.Fatalf("state %q", got)
	}
	if len(seen) != 1 || seen[0] != turn.Thinking {
		t.Fatalf("notify %v", seen)
	}
	url, err := hub.PNGDataURL(turn.Idle)
	if err != nil {
		t.Fatal(err)
	}
	if url[:22] != "data:image/png;base64," {
		t.Fatalf("url %q", url[:30])
	}
}

func TestHubReplyAccumulatesAndClears(t *testing.T) {
	hub := NewHub(Paths{})
	var seen []string
	hub.SetReplyEmitter(func(text string) {
		seen = append(seen, text)
	})
	hub.AppendReply("Привет")
	hub.AppendReply(", мир")
	if got := hub.Reply(); got != "Привет, мир" {
		t.Fatalf("reply %q", got)
	}
	hub.ClearReply()
	if hub.Reply() != "" {
		t.Fatalf("reply not cleared: %q", hub.Reply())
	}
	if len(seen) != 3 || seen[2] != "" {
		t.Fatalf("notify %v", seen)
	}
}

func TestListeningUsesIdleFrame(t *testing.T) {
	paths := Paths{Idle: "/tmp/idle.png", Thinking: "/tmp/t.png", Speaking: "/tmp/s.png", Error: "/tmp/e.png"}
	if paths.pathFor(turn.Listening) != paths.Idle {
		t.Fatal("listening should map to idle png")
	}
}

func writePNG(t *testing.T, dir, name string) {
	t.Helper()
	// Minimal valid PNG header chunk.
	data := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}