package avatar

import (
	"encoding/base64"
	"fmt"
	"os"
	"sync"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
)

// Hub tracks the current turn state and notifies listeners (for example the GUI).
type Hub struct {
	mu        sync.RWMutex
	paths     Paths
	state     turn.State
	reply     string
	emit      func(turn.State)
	emitReply func(string)
}

// NewHub returns a hub starting in idle.
func NewHub(paths Paths) *Hub {
	return &Hub{paths: paths, state: turn.Idle}
}

// Paths returns the configured frame locations.
func (h *Hub) Paths() Paths {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.paths
}

// FramePath returns the PNG path for a turn state.
func (h *Hub) FramePath(state turn.State) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.paths.pathFor(state)
}

// SetEmitter installs a callback invoked after each state change.
func (h *Hub) SetEmitter(fn func(turn.State)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.emit = fn
}

// SetReplyEmitter installs a callback invoked after the visible reply changes.
func (h *Hub) SetReplyEmitter(fn func(string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.emitReply = fn
}

// Reply is the companion text currently shown in the GUI.
func (h *Hub) Reply() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.reply
}

// ClearReply removes the visible companion text.
func (h *Hub) ClearReply() {
	h.SetReply("")
}

// SetReply replaces the visible companion text.
func (h *Hub) SetReply(text string) {
	h.mu.Lock()
	h.reply = text
	emit := h.emitReply
	h.mu.Unlock()
	if emit != nil {
		emit(text)
	}
}

// AppendReply adds a streamed chunk to the visible companion text.
func (h *Hub) AppendReply(chunk string) {
	if chunk == "" {
		return
	}
	h.mu.Lock()
	h.reply += chunk
	text := h.reply
	emit := h.emitReply
	h.mu.Unlock()
	if emit != nil {
		emit(text)
	}
}

// State is the current turn state.
func (h *Hub) State() turn.State {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.state
}

// Set updates the turn state and notifies listeners.
func (h *Hub) Set(state turn.State) {
	h.mu.Lock()
	h.state = state
	emit := h.emit
	h.mu.Unlock()
	if emit != nil {
		emit(state)
	}
}

// Notify re-emits the current state and reply.
func (h *Hub) Notify() {
	h.mu.RLock()
	state := h.state
	reply := h.reply
	emit := h.emit
	emitReply := h.emitReply
	h.mu.RUnlock()
	if emit != nil {
		emit(state)
	}
	if emitReply != nil {
		emitReply(reply)
	}
}

// PNGDataURL reads the frame for state and returns a data URL for WebView.
func (h *Hub) PNGDataURL(state turn.State) (string, error) {
	h.mu.RLock()
	path := h.paths.pathFor(state)
	h.mu.RUnlock()
	if path == "" {
		return "", fmt.Errorf("нет пути для состояния %s", state)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("кадр %s: %w", path, err)
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	return "data:image/png;base64," + encoded, nil
}