package effects_test

import (
	"slices"
	"testing"

	"github.com/aq35/go-status-write-vs-read-lab/robot"
	"github.com/aq35/go-status-write-vs-read-lab/robot/effects"
)

// fakeDisplay / fakeMotor は副作用の呼び出しを記録するテスト用の実装。
type fakeDisplay struct{ shown []robot.Expression }

func (d *fakeDisplay) ShowExpression(e robot.Expression) { d.shown = append(d.shown, e) }

type fakeMotor struct{ calls []string }

func (m *fakeMotor) Drive() { m.calls = append(m.calls, "drive") }
func (m *fakeMotor) Stop()  { m.calls = append(m.calls, "stop") }

type rig struct {
	r       *robot.Robot
	display *fakeDisplay
	motor   *fakeMotor
}

func newRig(t *testing.T, rules []robot.Rule) rig {
	t.Helper()
	g := rig{r: robot.New(rules), display: &fakeDisplay{}, motor: &fakeMotor{}}
	t.Cleanup(effects.AttachFace(g.r, g.display))
	t.Cleanup(effects.AttachMotor(g.r, g.motor))
	g.r.ReportBattery(80)
	return g
}

func (g rig) assert(t *testing.T, task robot.TaskState, battery robot.BatteryState, face robot.Expression, denyMove bool) {
	t.Helper()
	s := g.r.State()
	if s.Task != task || s.Battery != battery || s.Decision.Expression != face || s.Decision.Restrictions.DenyMove != denyMove {
		t.Fatalf("got task=%s battery=%s face=%s denyMove=%v (cause=%s active=%v), want task=%s battery=%s face=%s denyMove=%v",
			s.Task, s.Battery, s.Decision.Expression, s.Decision.Restrictions.DenyMove, s.Decision.Cause, s.Decision.Active,
			task, battery, face, denyMove)
	}
}

// 要件のシナリオ 1 → 2 → 3 を順に実行する。
func TestScenario_LowBattery_MotorFault_Recovery(t *testing.T) {
	g := newRig(t, nil)

	if !g.r.SendTask(robot.EvStartMove) {
		t.Fatal("start move rejected")
	}
	g.assert(t, robot.TaskMoving, robot.BatteryNormal, robot.FaceFocused, false)

	// 1. 移動中にバッテリー低下 → 疲れ顔。移動は続けられる。
	g.r.ReportBattery(15)
	g.assert(t, robot.TaskMoving, robot.BatteryLow, robot.FaceTired, false)

	// 2. モーター故障が重なる → 優先度ルールで即座に移動停止 + 深刻なエラー顔
	g.r.RaiseFault(robot.MotorError)
	g.assert(t, robot.TaskIdle, robot.BatteryLow, robot.FaceSeriousError, true)
	if got := g.r.State().Decision.Active; !slices.Equal(got, []string{"fault:MOTOR_ERROR", "battery:LOW", "task:IDLE"}) {
		t.Fatalf("active rules = %v", got)
	}

	// 3. モーター故障が復旧 → まだバッテリー低下中なので疲れ顔に戻る
	g.r.ClearFault(robot.MotorError)
	g.assert(t, robot.TaskIdle, robot.BatteryLow, robot.FaceTired, false)

	// 副作用側: 表情コントローラーが描画した順番
	wantFaces := []robot.Expression{
		robot.FaceNeutral, robot.FaceFocused, robot.FaceTired, robot.FaceSeriousError, robot.FaceTired,
	}
	if !slices.Equal(g.display.shown, wantFaces) {
		t.Fatalf("faces = %v, want %v", g.display.shown, wantFaces)
	}
	// 副作用側: モーターは駆動 → 故障で停止。復旧しても勝手に動き出さない。
	if !slices.Equal(g.motor.calls, []string{"drive", "stop"}) {
		t.Fatalf("motor = %v", g.motor.calls)
	}
}

// 故障中は移動開始がガード条件で拒否され、復旧後は再開できる。
func TestStartMoveRejectedWhileMotorFault(t *testing.T) {
	g := newRig(t, nil)
	g.r.RaiseFault(robot.MotorError)

	if g.r.SendTask(robot.EvStartMove) {
		t.Fatal("start move must be rejected while motor fault")
	}
	g.assert(t, robot.TaskIdle, robot.BatteryNormal, robot.FaceSeriousError, true)

	g.r.ClearFault(robot.MotorError)
	if !g.r.SendTask(robot.EvStartMove) {
		t.Fatal("start move must be accepted after recovery")
	}
	g.assert(t, robot.TaskMoving, robot.BatteryNormal, robot.FaceFocused, false)
}

// 開放閉鎖の確認: robot パッケージを一切変更せずに、新しい故障・表情・ルールを追加できる。
func TestExtension_NewFaultAndExpressionWithoutModifyingPackage(t *testing.T) {
	const (
		ArmError  robot.Fault      = "ARM_ERROR"
		FacePain  robot.Expression = "PAIN"
		Overheat  robot.Fault      = "OVERHEAT"
		FaceSweat robot.Expression = "SWEAT"
	)
	rules := append(robot.DefaultRules(),
		// 腕の故障: 移動はできるが会話は禁止。表情はモーター故障より下、カメラ故障より上。
		robot.FaultRule(ArmError, 70, FacePain, robot.Restrictions{DenyTalk: true}),
		// 過熱: 何よりも優先して止める
		robot.FaultRule(Overheat, 200, FaceSweat, robot.Restrictions{DenyMove: true, DenyTalk: true}),
	)
	g := newRig(t, rules)

	g.r.SendTask(robot.EvStartTalk)
	g.r.RaiseFault(ArmError)
	if s := g.r.State(); s.Task != robot.TaskIdle || s.Decision.Expression != FacePain {
		t.Fatalf("got %+v", s)
	}

	g.r.RaiseFault(robot.MotorError)
	g.r.RaiseFault(Overheat)
	if got := g.r.State().Decision.Expression; got != FaceSweat {
		t.Fatalf("face = %s", got)
	}
	g.r.ClearFault(Overheat)
	if got := g.r.State().Decision.Expression; got != robot.FaceSeriousError {
		t.Fatalf("face = %s", got)
	}
}

// 購読解除後は副作用が呼ばれない。
func TestDetach(t *testing.T) {
	r := robot.New(nil)
	d := &fakeDisplay{}
	detach := effects.AttachFace(r, d)
	detach()
	r.RaiseFault(robot.MotorError)
	if !slices.Equal(d.shown, []robot.Expression{robot.FaceNeutral}) {
		t.Fatalf("shown = %v", d.shown)
	}
}
