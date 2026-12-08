package robot

import "slices"

// Expression はロボットの表情。string 型なので、パッケージを変更せずに新しい表情を定義できる。
type Expression string

const (
	FaceNeutral      Expression = "NEUTRAL"       // 通常
	FaceFocused      Expression = "FOCUSED"       // 移動中の集中顔
	FaceSmile        Expression = "SMILE"         // 会話中の笑顔
	FaceTired        Expression = "TIRED"         // 疲れ顔（バッテリー低下）
	FaceExhausted    Expression = "EXHAUSTED"     // ぐったり顔（バッテリー残りわずか）
	FaceConfused     Expression = "CONFUSED"      // 困り顔（カメラ故障）
	FaceSeriousError Expression = "SERIOUS_ERROR" // 深刻なエラー顔
)

// Restrictions は行動制限。ゼロ値は「制限なし」。
type Restrictions struct {
	DenyMove bool
	DenyTalk bool
}

// Merge は 2 つの制限を合成する（どちらかが禁止なら禁止 = より厳しい方）。
func (r Restrictions) Merge(o Restrictions) Restrictions {
	return Restrictions{DenyMove: r.DenyMove || o.DenyMove, DenyTalk: r.DenyTalk || o.DenyTalk}
}

// Snapshot は 3 つの直交状態をまとめた、ある瞬間の状態。
type Snapshot struct {
	Task    TaskState
	Battery BatteryState
	Faults  FaultSet
}

func (s Snapshot) Equal(o Snapshot) bool {
	return s.Task == o.Task && s.Battery == o.Battery && s.Faults.Equal(o.Faults)
}

// Rule は優先度ルールの 1 行。
//   - When が成立している間、Restrict は常に（優先度に関係なく）合成される。
//   - Expression は、成立しているルールのうち Priority が最大のものが採用される。
//     Expression が空のルールは表情に関与しない（制限だけを課す）。
type Rule struct {
	Name       string
	Priority   int
	When       func(Snapshot) bool
	Expression Expression
	Restrict   Restrictions
}

// Decision は Arbiter の調停結果。
type Decision struct {
	Expression   Expression
	Restrictions Restrictions
	Cause        string   // 表情を決めたルール名
	Active       []string // 成立したルール名（優先度順）
}

func (d Decision) Equal(o Decision) bool {
	return d.Expression == o.Expression && d.Restrictions == o.Restrictions &&
		d.Cause == o.Cause && slices.Equal(d.Active, o.Active)
}

// Arbitrate は優先度調停器。副作用のない純粋関数。
// 同じ Snapshot と Rules からは常に同じ Decision を返す。
// 優先度が同じルールは、rules の並び順で先のものが勝つ。
func Arbitrate(s Snapshot, rules []Rule) Decision {
	active := make([]Rule, 0, len(rules))
	for _, r := range rules {
		if r.When(s) {
			active = append(active, r)
		}
	}
	slices.SortStableFunc(active, func(a, b Rule) int { return b.Priority - a.Priority })

	d := Decision{Expression: FaceNeutral, Cause: "default"}
	faceDecided := false
	for _, r := range active {
		d.Active = append(d.Active, r.Name)
		d.Restrictions = d.Restrictions.Merge(r.Restrict)
		if !faceDecided && r.Expression != "" {
			d.Expression, d.Cause, faceDecided = r.Expression, r.Name, true
		}
	}
	return d
}

// --- ルールを宣言するためのヘルパー ---

// FaultRule は「故障 f が発生している間」のルール。
func FaultRule(f Fault, priority int, face Expression, restrict Restrictions) Rule {
	return Rule{Name: "fault:" + string(f), Priority: priority, Expression: face, Restrict: restrict,
		When: func(s Snapshot) bool { return s.Faults.Has(f) }}
}

// BatteryRule は「バッテリーが状態 b の間」のルール。
func BatteryRule(b BatteryState, priority int, face Expression, restrict Restrictions) Rule {
	return Rule{Name: "battery:" + string(b), Priority: priority, Expression: face, Restrict: restrict,
		When: func(s Snapshot) bool { return s.Battery == b }}
}

// TaskRule は「タスクが状態 t の間」の通常時の表情。異常系より優先度を低くする。
func TaskRule(t TaskState, priority int, face Expression) Rule {
	return Rule{Name: "task:" + string(t), Priority: priority, Expression: face,
		When: func(s Snapshot) bool { return s.Task == t }}
}

// 優先度の目安。異常の深刻さ順に並べる。
const (
	PrioritySafetyCritical = 100 // 動くと危険
	PriorityCritical       = 90
	PriorityDegraded       = 60 // 機能が欠けている
	PriorityWarning        = 50 // 注意
	PriorityTask           = 10 // 通常の表情
)

// DefaultRules は標準の優先度ルール表。
// 新しい異常・表情はこの表（またはこの表に append した表）に行を足すだけで追加できる。
func DefaultRules() []Rule {
	return []Rule{
		FaultRule(MotorError, PrioritySafetyCritical, FaceSeriousError, Restrictions{DenyMove: true}),
		BatteryRule(BatteryCritical, PriorityCritical, FaceExhausted, Restrictions{DenyMove: true, DenyTalk: true}),
		FaultRule(CameraError, PriorityDegraded, FaceConfused, Restrictions{DenyMove: true}),
		BatteryRule(BatteryLow, PriorityWarning, FaceTired, Restrictions{}),

		TaskRule(TaskMoving, PriorityTask, FaceFocused),
		TaskRule(TaskTalking, PriorityTask, FaceSmile),
		TaskRule(TaskIdle, PriorityTask, FaceNeutral),
	}
}
