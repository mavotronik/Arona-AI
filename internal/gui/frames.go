//go:build gui

package gui

import (
	"net/http"
	"path"
	"strings"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
)

func avatarFramesHandler(hub *avatar.Hub, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/avatar/")
		if rel == r.URL.Path {
			next.ServeHTTP(w, r)
			return
		}
		rel = strings.TrimSuffix(path.Base(rel), ".png")
		state := turn.State(rel)
		switch state.Frame() {
		case turn.Idle, turn.Thinking, turn.Speaking, turn.Error:
		default:
			http.NotFound(w, r)
			return
		}
		file := hub.FramePath(state)
		if file == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, file)
	})
}