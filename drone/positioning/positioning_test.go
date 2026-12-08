package positioning

import "testing"

func TestPositioning(t *testing.T) {
	p := New(nil)
	if p.Follow("", Rear) {
		t.Fatal("follow without target must be rejected")
	}
	if !p.Follow("ENEMY_1", Front) || p.Snapshot() != (Snapshot{Follow, Context{"ENEMY_1", Front}}) {
		t.Fatalf("got %+v", p.Snapshot())
	}
	if !p.Follow(TargetUser, Rear) || p.Snapshot().Context != (Context{TargetUser, Rear}) {
		t.Fatalf("retarget: %+v", p.Snapshot())
	}
	if !p.GoHome(TargetUser) || p.Snapshot() != (Snapshot{GoHome, Context{TargetID: TargetUser}}) {
		t.Fatalf("got %+v", p.Snapshot())
	}
	if !p.Hold() || p.Snapshot() != (Snapshot{State: Hold}) {
		t.Fatalf("got %+v", p.Snapshot())
	}
}
