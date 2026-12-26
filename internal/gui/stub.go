//go:build !gui

package gui

import (
	"context"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
)

// Available reports whether this binary includes the Wails window.
func Available() bool {
	return false
}

// Quit is a no-op in CLI-only builds.
func Quit() {}

// Run is a stub for CLI-only builds.
func Run(context.Context, *avatar.Hub, string) error {
	return ErrUnavailable
}