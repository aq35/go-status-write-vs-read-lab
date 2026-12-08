package arbiter

import (
	"testing"

	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

// 調停器は純粋関数なので、ドローンを動かさずにスナップショットだけで検証できる。
func snap(a action.Mode, st stealth.State, b health.Battery, faults ...health.Fault) Snapshot {
	return Snapshot{
		Action:   a,
		Position: positioning.Snapshot{State: positioning.Follow, Context: positioning.Context{TargetID: "ENEMY_1", Offset: positioning.Front}},
		Stealth:  st,
		Health:   health.Snapshot{Battery: b, Faults: health.NewFaultSet(faults...)},
	}
}

func TestArbitrate_Table(t *testing.T) {
	chase := Route{Maneuver: ManeuverFollow, TargetID: "ENEMY_1", Offset: positioning.Front}
	home := Route{Maneuver: ManeuverGoHome, TargetID: positioning.TargetUser}
	land := Route{Maneuver: ManeuverEmergencyLand}

	for _, tc := range []struct {
		name   string
		in     Snapshot
		mode   OutputMode
		route  Route
		speed  Speed
		weapon WeaponMode
		face   Expression
	}{
		{"通常の戦闘", snap(action.Combat, stealth.Normal, health.Normal), ModeCombat, chase, SpeedNormal, WeaponIntercept, FaceCombat},
		{"探索中の武装故障は撤退しない", snap(action.Search, stealth.Normal, health.Normal, health.WeaponFault), ModeSearch, chase, SpeedNormal, WeaponSafe, FaceSearch},
		{"戦闘中の武装故障は撤退", snap(action.Combat, stealth.Normal, health.Normal, health.WeaponFault), ModeReturn, home, SpeedNormal, WeaponSafe, FaceTiredWarning},
		{"隠密は戦術顔より消灯を優先", snap(action.Search, stealth.Stealth, health.Normal), ModeSearch, chase, SpeedSilent, WeaponSafe, FaceLEDOff},
		{"撤退は隠密より強いが速度制限は残る", snap(action.Combat, stealth.Stealth, health.Low), ModeReturn, home, SpeedSilent, WeaponSafe, FaceTiredWarning},
		{"バッテリー危険は緊急着陸", snap(action.Combat, stealth.Normal, health.Critical), ModeEmergency, land, SpeedLanding, WeaponSafe, FaceCriticalError},
		{"緊急着陸は隠密も無視", snap(action.Combat, stealth.Stealth, health.Low, health.MotorFault, health.WeaponFault), ModeEmergency, land, SpeedLanding, WeaponSafe, FaceCriticalError},
		{"帰還モードの設定は帰還移動", snap(action.Return, stealth.Normal, health.Normal), ModeReturn, home, SpeedNormal, WeaponSafe, FaceReturn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := Arbitrate(tc.in, DefaultRules())
			if o.Mode != tc.mode || o.Flight.Route != tc.route || o.Flight.Speed != tc.speed || o.Weapon != tc.weapon || o.Face != tc.face {
				t.Fatalf("got %+v", o)
			}
		})
	}
}

func TestArbitrate_IsPure(t *testing.T) {
	in := snap(action.Combat, stealth.Stealth, health.Low, health.MotorFault)
	rules := DefaultRules()
	if Arbitrate(in, rules) != Arbitrate(in, rules) {
		t.Fatal("not deterministic")
	}
	if in.Health.Faults.Len() != 1 || in.Stealth != stealth.Stealth {
		t.Fatal("input modified")
	}
}

func TestArbitrate_UnknownModeFallsBackToSafe(t *testing.T) {
	o := Arbitrate(snap("UNKNOWN", stealth.Normal, health.Normal), DefaultRules())
	if o.Weapon != WeaponSafe || o.Face != FaceNeutral || o.Source.Weapon != "fallback" {
		t.Fatalf("got %+v", o)
	}
}
