package drone_test

import (
	"slices"
	"testing"

	"github.com/aq35/go-status-write-vs-read-lab/drone"
	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/arbiter"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/output"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

type rig struct {
	d      *drone.Drone
	flight *output.MockFlight
	weapon *output.MockWeapon
	face   *output.MockFace
}

func newRig(t *testing.T, opts drone.Options) rig {
	t.Helper()
	g := rig{d: drone.New(opts), flight: &output.MockFlight{}, weapon: &output.MockWeapon{}, face: &output.MockFace{}}
	t.Cleanup(output.Bind(g.d, output.Controllers{Flight: g.flight, Weapon: g.weapon, Face: g.face}))
	g.d.ReportBattery(90)
	return g
}

// want は期待する出力。Source（どのルールが決めたか）は個別に確認する。
type want struct {
	mode   arbiter.OutputMode
	route  arbiter.Route
	speed  arbiter.Speed
	weapon arbiter.WeaponMode
	face   arbiter.Expression
}

func (g rig) expect(t *testing.T, w want) {
	t.Helper()
	o := g.d.Output()
	got := want{o.Mode, o.Flight.Route, o.Flight.Speed, o.Weapon, o.Face}
	if got != w {
		t.Fatalf("output mismatch\n got: %+v\nwant: %+v\nsource: %+v", got, w, o.Source)
	}
	// 副作用側（モック）にも同じ指令が届いていること
	if g.flight.Current != o.Flight || g.weapon.Current != o.Weapon {
		t.Fatalf("controllers not in sync: flight=%+v weapon=%s", g.flight.Current, g.weapon.Current)
	}
	if g.face.LEDOn != (o.Face != arbiter.FaceLEDOff) {
		t.Fatalf("LED state not in sync: ledOn=%v face=%s", g.face.LEDOn, o.Face)
	}
}

// 4 軸の「設定・事実」は調停で上書きされても変わらないことを確認する。
func (g rig) expectAxes(t *testing.T, a action.Mode, p positioning.State, s stealth.State, b health.Battery, faults ...health.Fault) {
	t.Helper()
	sn := g.d.Snapshot()
	if sn.Action != a || sn.Position.State != p || sn.Stealth != s || sn.Health.Battery != b ||
		!slices.Equal(sn.Health.Faults.List(), faults) {
		t.Fatalf("axes = %+v", sn)
	}
}

var (
	rearOfUser = arbiter.Route{Maneuver: arbiter.ManeuverFollow, TargetID: positioning.TargetUser, Offset: positioning.Rear}
	homeToUser = arbiter.Route{Maneuver: arbiter.ManeuverGoHome, TargetID: positioning.TargetUser}
	landNow    = arbiter.Route{Maneuver: arbiter.ManeuverEmergencyLand}
)

// シナリオ A → B → C を順に実行する。
func TestScenario_Rearguard_Stealth_CompoundFaults(t *testing.T) {
	g := newRig(t, drone.Options{})

	// ---- シナリオA: 殿（しんがり）迎撃 ----
	if !g.d.SendAction(action.Engage) || !g.d.Follow(positioning.TargetUser, positioning.Rear) {
		t.Fatal("command rejected")
	}
	g.expect(t, want{arbiter.ModeCombat, rearOfUser, arbiter.SpeedNormal, arbiter.WeaponIntercept, arbiter.FaceCombat})
	if !g.weapon.Current.FireAllowed() {
		t.Fatal("A: 迎撃許可が出ていない")
	}

	// ---- シナリオB: 隠密の優先 ----
	g.d.SendStealth(stealth.Enable)
	// 戦闘・追尾・迎撃は維持。速度制限と LED 消灯だけが上乗せされる。
	g.expect(t, want{arbiter.ModeCombat, rearOfUser, arbiter.SpeedSilent, arbiter.WeaponIntercept, arbiter.FaceLEDOff})
	if !g.flight.SpeedLimited() || g.face.LEDOn {
		t.Fatal("B: 速度制限または LED 消灯が効いていない")
	}
	if src := g.d.Output().Source; src.Route != "tactics" || src.Speed != "stealth" || src.Face != "stealth" {
		t.Fatalf("B: source = %+v", src)
	}

	// ---- シナリオC-1: バッテリー低下 → 帰還へ上書き ----
	g.d.ReportBattery(15)
	// 隠密の速度制限は帰還ルールが主張しないので残り、静音のまま帰還する。
	g.expect(t, want{arbiter.ModeReturn, homeToUser, arbiter.SpeedSilent, arbiter.WeaponSafe, arbiter.FaceTiredWarning})
	// 上書きされたのは出力だけで、各軸の設定は戦闘・追尾・隠密のまま
	g.expectAxes(t, action.Combat, positioning.Follow, stealth.Stealth, health.Low)

	// ---- シナリオC-2: モーター故障が重複 → 緊急着陸 ----
	g.d.RaiseFault(health.MotorFault)
	g.expect(t, want{arbiter.ModeEmergency, landNow, arbiter.SpeedLanding, arbiter.WeaponSafe, arbiter.FaceCriticalError})
	if src := g.d.Output().Source; src != (arbiter.Source{
		Mode: "survival:MOTOR_FAULT", Route: "survival:MOTOR_FAULT", Speed: "survival:MOTOR_FAULT",
		Weapon: "survival:MOTOR_FAULT", Face: "survival:MOTOR_FAULT"}) {
		t.Fatalf("C-2: 生存ルールが全チャンネルを決めていない: %+v", src)
	}

	// ---- シナリオC-3: モーター故障が復旧 → 自動的に帰還へ戻る ----
	g.d.ClearFault(health.MotorFault)
	g.expect(t, want{arbiter.ModeReturn, homeToUser, arbiter.SpeedSilent, arbiter.WeaponSafe, arbiter.FaceTiredWarning})
	g.expectAxes(t, action.Combat, positioning.Follow, stealth.Stealth, health.Low)

	// ---- 副作用側に届いた指令の履歴 ----
	if want := []arbiter.Expression{
		arbiter.FaceSearch, // 初期状態（探索・ホバリング）
		arbiter.FaceCombat, arbiter.FaceLEDOff, arbiter.FaceTiredWarning, arbiter.FaceCriticalError, arbiter.FaceTiredWarning,
	}; !slices.Equal(g.face.History, want) {
		t.Fatalf("face history = %v", g.face.History)
	}
	if want := []arbiter.WeaponMode{
		arbiter.WeaponSafe, arbiter.WeaponIntercept, arbiter.WeaponSafe,
	}; !slices.Equal(g.weapon.History, want) {
		t.Fatalf("weapon history = %v", g.weapon.History)
	}
	if want := []arbiter.Speed{
		arbiter.SpeedNormal, arbiter.SpeedSilent, arbiter.SpeedLanding, arbiter.SpeedSilent,
	}; !slices.Equal(speeds(g.flight.History), want) {
		t.Fatalf("speed history = %v", speeds(g.flight.History))
	}
}

func speeds(h []arbiter.FlightCommand) []arbiter.Speed {
	var out []arbiter.Speed
	for _, c := range h {
		if len(out) == 0 || out[len(out)-1] != c.Speed {
			out = append(out, c.Speed)
		}
	}
	return out
}

// 原因が解消すれば、上書きされていた設定どおりの戦術に戻る。
func TestOverrideIsReleasedWhenCauseClears(t *testing.T) {
	g := newRig(t, drone.Options{})
	g.d.SendAction(action.Engage)
	g.d.Follow(positioning.TargetUser, positioning.Rear)

	g.d.RaiseFault(health.WeaponFault)
	g.expect(t, want{arbiter.ModeReturn, homeToUser, arbiter.SpeedNormal, arbiter.WeaponSafe, arbiter.FaceTiredWarning})

	g.d.ClearFault(health.WeaponFault)
	g.expect(t, want{arbiter.ModeCombat, rearOfUser, arbiter.SpeedNormal, arbiter.WeaponIntercept, arbiter.FaceCombat})
}

// 開放閉鎖: 既存パッケージを変更せずに、新しい故障ルールと新しい戦術（行動モード）を追加できる。
func TestExtension_NewFaultRuleAndNewTactic(t *testing.T) {
	const (
		Patrol      action.Mode        = "PATROL"
		StartPatrol action.Event       = "START_PATROL"
		FacePatrol  arbiter.Expression = "PATROL_FACE"
		FaceBlind   arbiter.Expression = "BLIND_WARNING"
	)

	// 新しい戦術: 遷移テーブルに行を足し、戦術表に 1 行足す
	transitions := append(slices.Clone(action.Transitions),
		action.Transition{From: []action.Mode{action.Search}, Event: StartPatrol, To: Patrol},
		action.Transition{From: []action.Mode{Patrol}, Event: action.Recall, To: action.Return},
	)
	tactics := arbiter.DefaultTactics()
	tactics[Patrol] = arbiter.Tactic{Weapon: arbiter.WeaponSafe, Face: FacePatrol}

	// 新しい故障ルール: センサー故障時は追尾できないのでその場でホバリング（撤退より弱く、隠密より強い）
	sensor := arbiter.Rule{
		Name: "degraded:SENSOR_FAULT", Tier: 2, When: arbiter.HasFault(health.SensorFault),
		Claim: func(arbiter.Snapshot) arbiter.Claim {
			hold, face := arbiter.Route{Maneuver: arbiter.ManeuverHold}, FaceBlind
			return arbiter.Claim{Route: &hold, Face: &face}
		},
	}
	rules := append(arbiter.RulesWith(tactics), sensor)

	g := newRig(t, drone.Options{Rules: rules, ActionTransitions: transitions})
	if !g.d.SendAction(StartPatrol) {
		t.Fatal("patrol rejected")
	}
	g.d.Follow(positioning.TargetUser, positioning.Front)
	g.expect(t, want{"PATROL", arbiter.Route{Maneuver: arbiter.ManeuverFollow, TargetID: positioning.TargetUser, Offset: positioning.Front},
		arbiter.SpeedNormal, arbiter.WeaponSafe, FacePatrol})

	g.d.RaiseFault(health.SensorFault)
	g.expect(t, want{"PATROL", arbiter.Route{Maneuver: arbiter.ManeuverHold}, arbiter.SpeedNormal, arbiter.WeaponSafe, FaceBlind})

	// 生存ルールは追加ルールより常に強い
	g.d.ReportBattery(3)
	g.expect(t, want{arbiter.ModeEmergency, landNow, arbiter.SpeedLanding, arbiter.WeaponSafe, arbiter.FaceCriticalError})
}

// 出力が変わらないイベントでは購読者に通知しない。
func TestNoNotificationWithoutChange(t *testing.T) {
	d := drone.New(drone.Options{})
	n := 0
	d.Subscribe(func(_, _ arbiter.ControlOutput) { n++ })
	d.SendAction(action.Disengage) // SEARCH に DISENGAGE は無い → 無視
	d.ReportBattery(80)
	d.RaiseFault(health.SensorFault) // 標準ルールには無い故障
	if n != 0 {
		t.Fatalf("notified %d times", n)
	}
}
