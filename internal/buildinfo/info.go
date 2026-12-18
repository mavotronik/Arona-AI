package buildinfo

// Commit and Date are set by the Makefile with -ldflags.
var (
	Commit = "unknown"
	Date   = "unknown"
)

// Context is the build stamp added to the Hermes instructions.
func Context() string {
	return "Клиент собран " + Date + " из коммита " + Commit + "."
}
