package robot

import (
	"slices"
	"testing"
)

// Arbiter は純粋関数なので、ロボットを動かさずに Snapshot だけでテストできる。
func TestArbitrate_LowBatteryAndCameraError(t *testing.T) {
	s := Snapshot{Task: TaskMoving, Battery: BatteryLow, Faults: NewFaultSet(CameraError)}
	d := Arbitrate(s, DefaultRules())

	if d.Expression != FaceConfused || d.Cause != "fault:CAMERA_ERROR" {
		t.Fatalf("got %+v", d)
	}
	if !d.Restrictions.DenyMove || d.Restrictions.DenyTalk {
		t.Fatalf("restrictions = %+v", d.Restrictions)
	}
	if !slices.Equal(d.Active, []string{"fault:CAMERA_ERROR", "battery:LOW", "task:MOVING"}) {
		t.Fatalf("active = %v", d.Active)
	}
}

func TestArbitrate_RestrictionsMergeAcrossPriorities(t *testing.T) {
	// 表情はモーター故障が勝つが、会話禁止は優先度の低いバッテリー CRITICAL からも合成される
	s := Snapshot{Task: TaskIdle, Battery: BatteryCritical, Faults: NewFaultSet(MotorError)}
	d := Arbitrate(s, DefaultRules())
	if d.Expression != FaceSeriousError || d.Restrictions != (Restrictions{DenyMove: true, DenyTalk: true}) {
		t.Fatalf("got %+v", d)
	}
}

func TestArbitrate_IsPure(t *testing.T) {
	s := Snapshot{Task: TaskIdle, Battery: BatteryLow, Faults: NewFaultSet(MotorError)}
	rules := DefaultRules()
	a, b := Arbitrate(s, rules), Arbitrate(s, rules)
	if !a.Equal(b) || !s.Faults.Has(MotorError) || s.Faults.Len() != 1 {
		t.Fatal("Arbitrate must be deterministic and must not modify its input")
	}
}

func TestArbitrate_NoRuleMatched(t *testing.T) {
	d := Arbitrate(Snapshot{}, nil)
	if d.Expression != FaceNeutral || d.Restrictions != (Restrictions{}) {
		t.Fatalf("got %+v", d)
	}
}

func TestBattery_Hysteresis(t *testing.T) {
	r := New(nil)
	for _, tc := range []struct {
		level int
		want  BatteryState
	}{
		{80, BatteryNormal},
		{20, BatteryLow},
		{25, BatteryLow}, // 復帰閾値(30)未満なので LOW のまま
		{30, BatteryNormal},
		{4, BatteryCritical},
		{8, BatteryCritical}, // 復帰閾値(10)未満
		{12, BatteryLow},
		{50, BatteryNormal},
	} {
		r.ReportBattery(tc.level)
		if got := r.State().Battery; got != tc.want {
			t.Fatalf("level %d: battery = %s, want %s", tc.level, got, tc.want)
		}
	}
}

func TestBatteryCritical_StopsTalking(t *testing.T) {
	r := New(nil)
	r.SendTask(EvStartTalk)
	r.ReportBattery(3)
	if s := r.State(); s.Task != TaskIdle || s.Decision.Expression != FaceExhausted {
		t.Fatalf("got task=%s face=%s", s.Task, s.Decision.Expression)
	}
}

func TestFaultSet_IsImmutable(t *testing.T) {
	a := NewFaultSet(MotorError)
	b := a.With(CameraError)
	c := b.Without(MotorError)
	if a.Len() != 1 || b.Len() != 2 || !slices.Equal(c.List(), []Fault{CameraError}) {
		t.Fatalf("a=%v b=%v c=%v", a.List(), b.List(), c.List())
	}
	var zero FaultSet
	if !zero.With(MotorError).Has(MotorError) {
		t.Fatal("zero FaultSet must be usable")
	}
}

// 状態が変わらないイベントでは購読者に通知しない。
func TestNoNotificationWithoutChange(t *testing.T) {
	r := New(nil)
	n := 0
	r.Subscribe(func(_, _ State) { n++ })
	r.SendTask(EvArrive)     // IDLE で ARRIVE は未定義 → 無視
	r.ReportBattery(90)      // NORMAL のまま
	r.ClearFault(MotorError) // 発生していない故障の復旧
	if n != 0 {
		t.Fatalf("notified %d times", n)
	}
}
