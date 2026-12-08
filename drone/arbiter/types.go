// Package arbiter は中央の調停器。4 つの直交軸のスナップショットから
// 最終的な制御指令（ControlOutput）を決める純粋関数 Arbitrate を提供する。
package arbiter

import (
	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

// Snapshot は 4 つの直交軸の、ある瞬間の状態。調停器の唯一の入力。
type Snapshot struct {
	Action   action.Mode
	Position positioning.Snapshot
	Stealth  stealth.State
	Health   health.Snapshot
}

// OutputMode は実際に実行される行動モード（行動モード軸の設定とは異なりうる）。
type OutputMode string

const (
	ModeSearch    OutputMode = "SEARCH"
	ModeCombat    OutputMode = "COMBAT"
	ModeReturn    OutputMode = "RETURN"
	ModeEmergency OutputMode = "EMERGENCY"
)

// Maneuver は飛行の種類。
type Maneuver string

const (
	ManeuverFollow        Maneuver = "FOLLOW"
	ManeuverHold          Maneuver = "HOLD"
	ManeuverGoHome        Maneuver = "GO_HOME"
	ManeuverEmergencyLand Maneuver = "EMERGENCY_LAND"
)

// Route は飛行の種類と目標。
type Route struct {
	Maneuver Maneuver
	TargetID string
	Offset   positioning.Offset
}

// Speed は速度プロファイル。
type Speed string

const (
	SpeedNormal  Speed = "NORMAL"
	SpeedSilent  Speed = "SILENT"  // 静音のための速度制限
	SpeedLanding Speed = "LANDING" // 着陸降下
)

// WeaponMode は武装の制御モード。
type WeaponMode string

const (
	WeaponSafe      WeaponMode = "SAFE"      // 安全装置 ON（攻撃不可）
	WeaponIntercept WeaponMode = "INTERCEPT" // 迎撃モード（攻撃許可）
)

// FireAllowed は攻撃が許可されているか。
func (w WeaponMode) FireAllowed() bool { return w == WeaponIntercept }

// Expression は表情（LED 表示）。string 型なので、パッケージを変更せずに追加できる。
type Expression string

const (
	FaceNeutral       Expression = "NEUTRAL"
	FaceSearch        Expression = "SEARCH_FACE"
	FaceCombat        Expression = "COMBAT_FACE"
	FaceReturn        Expression = "RETURN_FACE"
	FaceTiredWarning  Expression = "TIRED_WARNING"
	FaceCriticalError Expression = "CRITICAL_ERROR"
	FaceLEDOff        Expression = "LED_OFF" // 表情・LED を強制消灯
)

// FlightCommand は FlightController への指令。
type FlightCommand struct {
	Route Route
	Speed Speed
}

// Source は各チャンネルを決めたルール名（なぜその指令になったかの説明）。
type Source struct {
	Mode, Route, Speed, Weapon, Face string
}

// ControlOutput は調停器の出力。比較可能な値型なので == で変化を検出できる。
type ControlOutput struct {
	Mode   OutputMode
	Flight FlightCommand
	Weapon WeaponMode
	Face   Expression
	Source Source
}
