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
	mu    sync.RWMutex
	paths Paths
	state turn.State
	emit  func(turn.State)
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

// Notify re-emits the current state.
func (h *Hub) Notify() {
	h.mu.RLock()
	state := h.state
	emit := h.emit
	h.mu.RUnlock()
	if emit != nil {
		emit(state)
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