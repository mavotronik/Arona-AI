package cli

import "testing"

func TestLineEditMovesCursorAndInserts(t *testing.T) {
	var ed lineEdit
	for _, r := range "привет" {
		ed.insert(r)
	}
	ed.apply("[D")
	ed.apply("[D")
	ed.insert('!')
	if got := string(ed.runes); got != "прив!ет" {
		t.Fatalf("text %q", got)
	}
	if ed.cursor != 5 {
		t.Fatalf("cursor %d", ed.cursor)
	}
	ed.apply("[C")
	ed.backspace()
	if got := string(ed.runes); got != "прив!т" {
		t.Fatalf("after backspace %q", got)
	}
	ed.apply("[H")
	ed.apply("[3~")
	if got := string(ed.runes); got != "рив!т" {
		t.Fatalf("after delete %q", got)
	}
}
