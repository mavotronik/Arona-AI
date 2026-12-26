package turn

// State is a dialog-turn visual state shared by CLI, PNG, Live2D, and 3D.
type State string

const (
	Idle       State = "idle"
	Listening  State = "listening"
	Thinking   State = "thinking"
	Speaking   State = "speaking"
	Error      State = "error"
)

// Frame returns which configured PNG to show. Listening reuses idle until MVP-3.
func (s State) Frame() State {
	if s == Listening {
		return Idle
	}
	return s
}