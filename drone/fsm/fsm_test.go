package fsm

import "testing"

func TestSend(t *testing.T) {
	type ext struct{ n int }
	m := New("A", ext{}, []Rule[string, string, int, ext]{
		{From: []string{"A"}, Event: "go", Guard: func(_ ext, p int) bool { return p > 10 }, To: "BIG",
			Assign: func(_ ext, p int) ext { return ext{p} }},
		{From: []string{"A"}, Event: "go", To: "SMALL"},
		{Event: "reset", To: "A"}, // From 空 = どこからでも
	})
	if !m.Send("go", 42) || m.State() != "BIG" || m.Ext().n != 42 {
		t.Fatalf("state=%s ext=%v", m.State(), m.Ext())
	}
	if m.Send("go", 1) {
		t.Fatal("BIG has no 'go' row")
	}
	if !m.Send("reset", 0) || !m.Send("go", 1) || m.State() != "SMALL" || m.Ext().n != 42 {
		t.Fatalf("state=%s ext=%v", m.State(), m.Ext())
	}
}
