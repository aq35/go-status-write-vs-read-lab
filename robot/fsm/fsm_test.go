package fsm

import "testing"

func TestMachine_FirstMatchingGuardWins(t *testing.T) {
	m := New("A", []Transition[string, string, int]{
		{From: "A", Event: "go", Guard: func(n int) bool { return n > 10 }, To: "BIG"},
		{From: "A", Event: "go", To: "SMALL"},
	})
	if !m.Can("go", 11) || m.Can("unknown", 0) {
		t.Fatal("Can mismatch")
	}
	if !m.Fire("go", 3) || m.State() != "SMALL" {
		t.Fatalf("state = %s", m.State())
	}
	if m.Fire("go", 3) { // SMALL に go の行は無い
		t.Fatal("undefined transition must be ignored")
	}
}
