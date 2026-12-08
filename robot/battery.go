package robot

import "github.com/aq35/go-status-write-vs-read-lab/robot/fsm"

// BatteryState はバッテリーの直交状態。
type BatteryState string

const (
	BatteryNormal   BatteryState = "NORMAL"
	BatteryLow      BatteryState = "LOW"
	BatteryCritical BatteryState = "CRITICAL"
)

// BatteryEvent はバッテリー状態へのイベント。ガード条件のコンテキストは残量(%)。
type BatteryEvent string

const EvBatteryLevel BatteryEvent = "BATTERY_LEVEL"

func atMost(p int) func(int) bool  { return func(level int) bool { return level <= p } }
func atLeast(p int) func(int) bool { return func(level int) bool { return level >= p } }

// 閾値。復帰側を高めにしてヒステリシスを持たせ、境界付近でのばたつきを防ぐ。
const (
	lowEnter      = 20
	lowExit       = 30
	criticalEnter = 5
	criticalExit  = 10
)

// BatteryTransitions はバッテリー状態の遷移テーブル。上の行ほど優先。
var BatteryTransitions = []fsm.Transition[BatteryState, BatteryEvent, int]{
	{From: BatteryNormal, Event: EvBatteryLevel, Guard: atMost(criticalEnter), To: BatteryCritical},
	{From: BatteryNormal, Event: EvBatteryLevel, Guard: atMost(lowEnter), To: BatteryLow},

	{From: BatteryLow, Event: EvBatteryLevel, Guard: atMost(criticalEnter), To: BatteryCritical},
	{From: BatteryLow, Event: EvBatteryLevel, Guard: atLeast(lowExit), To: BatteryNormal},

	{From: BatteryCritical, Event: EvBatteryLevel, Guard: atLeast(lowExit), To: BatteryNormal},
	{From: BatteryCritical, Event: EvBatteryLevel, Guard: atLeast(criticalExit), To: BatteryLow},
}
