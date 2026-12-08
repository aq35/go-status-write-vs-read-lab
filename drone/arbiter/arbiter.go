package arbiter

import "slices"

// Tier は優先度。数値が小さいほど強い（仕様の「優先度1〜4」にそのまま対応）。
const (
	TierSurvival = 1 // 生存・緊急安全
	TierRetreat  = 2 // 戦術的撤退
	TierStealth  = 3 // 隠密の制約適用
	TierTactics  = 4 // 通常戦術の実行
)

// Claim はルールが決めたい出力。nil のチャンネルには関与しない。
//
// 出力は 5 つのチャンネル（行動・経路・速度・武装・表情）に分かれていて、
// 各チャンネルは「成立しているルールのうち最も強いもの」が決める。
// たとえば隠密ルールは速度と表情だけを主張するので、戦闘ルールの経路・武装はそのまま残る。
type Claim struct {
	Mode   *OutputMode
	Route  *Route
	Speed  *Speed
	Weapon *WeaponMode
	Face   *Expression
}

// Rule は優先度ルール表の 1 行。
type Rule struct {
	Name  string
	Tier  int
	When  func(Snapshot) bool
	Claim func(Snapshot) Claim
}

// fallback はどのルールも決めなかったチャンネルを安全側で埋める。
var fallback = Rule{
	Name: "fallback",
	When: func(Snapshot) bool { return true },
	Claim: func(s Snapshot) Claim {
		return Claim{
			Mode: ptr(OutputMode(s.Action)), Route: ptr(Route{Maneuver: ManeuverHold}),
			Speed: ptr(SpeedNormal), Weapon: ptr(WeaponSafe), Face: ptr(FaceNeutral),
		}
	},
}

// Arbitrate は調停器。副作用のない純粋関数で、同じ入力からは常に同じ出力を返す。
//
//  1. When が成立するルールを集め、Tier の小さい順（強い順）に並べる。同じ Tier は rules の並び順。
//  2. チャンネルごとに、最初にそのチャンネルを主張したルールの値を採用する。
//  3. 残ったチャンネルは fallback（停止・安全装置 ON）で埋める。
func Arbitrate(s Snapshot, rules []Rule) ControlOutput {
	active := make([]Rule, 0, len(rules)+1)
	for _, r := range rules {
		if r.When(s) {
			active = append(active, r)
		}
	}
	slices.SortStableFunc(active, func(a, b Rule) int { return a.Tier - b.Tier })
	active = append(active, fallback)

	var c Claim
	var src Source
	for _, r := range active {
		cl := r.Claim(s)
		take(&c.Mode, cl.Mode, &src.Mode, r.Name)
		take(&c.Route, cl.Route, &src.Route, r.Name)
		take(&c.Speed, cl.Speed, &src.Speed, r.Name)
		take(&c.Weapon, cl.Weapon, &src.Weapon, r.Name)
		take(&c.Face, cl.Face, &src.Face, r.Name)
	}
	return ControlOutput{
		Mode:   *c.Mode,
		Flight: FlightCommand{Route: *c.Route, Speed: *c.Speed},
		Weapon: *c.Weapon,
		Face:   *c.Face,
		Source: src,
	}
}

// take はまだ誰も決めていないチャンネルにだけ値を入れる。
func take[T any](slot **T, v *T, src *string, name string) {
	if *slot == nil && v != nil {
		*slot, *src = v, name
	}
}

func ptr[T any](v T) *T { return &v }
