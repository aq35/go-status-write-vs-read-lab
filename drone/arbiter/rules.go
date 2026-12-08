package arbiter

import (
	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

// ---- 条件（述語）。ルールの When を組み立てる部品 ----

type Pred = func(Snapshot) bool

func HasFault(f health.Fault) Pred    { return func(s Snapshot) bool { return s.Health.Faults.Has(f) } }
func BatteryIs(b health.Battery) Pred { return func(s Snapshot) bool { return s.Health.Battery == b } }
func ActionIs(m action.Mode) Pred     { return func(s Snapshot) bool { return s.Action == m } }
func StealthIs(st stealth.State) Pred { return func(s Snapshot) bool { return s.Stealth == st } }
func Always() Pred                    { return func(Snapshot) bool { return true } }
func All(ps ...Pred) Pred {
	return func(s Snapshot) bool {
		for _, p := range ps {
			if !p(s) {
				return false
			}
		}
		return true
	}
}

func fixed(c Claim) func(Snapshot) Claim { return func(Snapshot) Claim { return c } }

// ---- ルールの部品 ----

// Survival は優先度1: 他のすべてを無視して強制緊急着陸。全チャンネルを主張する。
func Survival(name string, when Pred) Rule {
	return Rule{Name: "survival:" + name, Tier: TierSurvival, When: when, Claim: fixed(Claim{
		Mode:   ptr(ModeEmergency),
		Route:  ptr(Route{Maneuver: ManeuverEmergencyLand}),
		Speed:  ptr(SpeedLanding),
		Weapon: ptr(WeaponSafe),
		Face:   ptr(FaceCriticalError),
	})}
}

// Retreat は優先度2: ユーザーのもとへ帰還させる。速度は主張しないので、隠密中なら静音のまま帰る。
func Retreat(name string, when Pred) Rule {
	return Rule{Name: "retreat:" + name, Tier: TierRetreat, When: when, Claim: fixed(Claim{
		Mode:   ptr(ModeReturn),
		Route:  ptr(Route{Maneuver: ManeuverGoHome, TargetID: positioning.TargetUser}),
		Weapon: ptr(WeaponSafe),
		Face:   ptr(FaceTiredWarning),
	})}
}

// StealthConstraint は優先度3: 速度制限と表情・LED の消灯だけを主張する。
// 行動・経路・武装には関与しないので、戦闘や追尾はそのまま続く。
func StealthConstraint() Rule {
	return Rule{Name: "stealth", Tier: TierStealth, When: StealthIs(stealth.Stealth), Claim: fixed(Claim{
		Speed: ptr(SpeedSilent),
		Face:  ptr(FaceLEDOff),
	})}
}

// Tactic は行動モードごとの通常時の武装と表情。
type Tactic struct {
	Weapon WeaponMode
	Face   Expression
}

// TacticTable は行動モード → 戦術の対応表。新しい戦術はここに 1 行足す。
type TacticTable map[action.Mode]Tactic

// DefaultTactics は標準の戦術表（呼ぶたびに新しいコピーを返す）。
func DefaultTactics() TacticTable {
	return TacticTable{
		action.Search: {Weapon: WeaponSafe, Face: FaceSearch},
		action.Combat: {Weapon: WeaponIntercept, Face: FaceCombat},
		action.Return: {Weapon: WeaponSafe, Face: FaceReturn},
	}
}

// maneuverOf はポジショニング軸の状態 → 飛行の種類。
var maneuverOf = map[positioning.State]Maneuver{
	positioning.Follow: ManeuverFollow,
	positioning.Hold:   ManeuverHold,
	positioning.GoHome: ManeuverGoHome,
}

// ReturnHome は優先度4: 行動モードが RETURN なら経路は帰還移動にする（同じ Tier で Tactics より先に置く）。
func ReturnHome() Rule {
	return Rule{Name: "tactics:return-home", Tier: TierTactics, When: ActionIs(action.Return), Claim: fixed(Claim{
		Route: ptr(Route{Maneuver: ManeuverGoHome, TargetID: positioning.TargetUser}),
	})}
}

// Tactics は優先度4: 設定された行動モードとポジショニングをそのまま実行する。
// 戦術表に無い行動モードの武装・表情は主張しない（fallback が安全側で埋める）。
func Tactics(table TacticTable) Rule {
	return Rule{Name: "tactics", Tier: TierTactics, When: Always(), Claim: func(s Snapshot) Claim {
		c := Claim{
			Mode:  ptr(OutputMode(s.Action)),
			Route: ptr(Route{Maneuver: maneuverOf[s.Position.State], TargetID: s.Position.Context.TargetID, Offset: s.Position.Context.Offset}),
			Speed: ptr(SpeedNormal),
		}
		if t, ok := table[s.Action]; ok {
			c.Weapon, c.Face = ptr(t.Weapon), ptr(t.Face)
		}
		return c
	}}
}

// RulesWith は標準の安全ルールに、指定した戦術表を組み合わせたルール表を返す。
func RulesWith(tactics TacticTable) []Rule {
	return []Rule{
		Survival("MOTOR_FAULT", HasFault(health.MotorFault)),
		Survival("BATTERY_CRITICAL", BatteryIs(health.Critical)),
		Retreat("BATTERY_LOW", BatteryIs(health.Low)),
		Retreat("WEAPON_FAULT_IN_COMBAT", All(ActionIs(action.Combat), HasFault(health.WeaponFault))),
		StealthConstraint(),
		ReturnHome(),
		Tactics(tactics),
	}
}

// DefaultRules は標準の優先度ルール表。
func DefaultRules() []Rule { return RulesWith(DefaultTactics()) }
