// Package health は直交軸④「システム健全性」（バッテリー状態 + 故障の集合）。
// 他の軸の状態は一切知らない。
package health

import (
	"maps"
	"slices"

	"github.com/aq35/go-status-write-vs-read-lab/drone/fsm"
)

// ---- バッテリー ----

type Battery string

const (
	Normal   Battery = "NORMAL"
	Low      Battery = "LOW"
	Critical Battery = "CRITICAL"
)

type BatteryEvent string

const EvLevel BatteryEvent = "LEVEL"

// BatteryTransition のペイロードは残量(%)。
type BatteryTransition = fsm.Rule[Battery, BatteryEvent, int, struct{}]

func atMost(p int) func(struct{}, int) bool  { return func(_ struct{}, lv int) bool { return lv <= p } }
func atLeast(p int) func(struct{}, int) bool { return func(_ struct{}, lv int) bool { return lv >= p } }

// 復帰側を高めにしたヒステリシス付きの閾値。
const (
	LowEnter      = 20
	LowExit       = 30
	CriticalEnter = 5
	CriticalExit  = 10
)

// BatteryTransitions は上の行ほど優先。
var BatteryTransitions = []BatteryTransition{
	{From: []Battery{Normal, Low}, Event: EvLevel, Guard: atMost(CriticalEnter), To: Critical},
	{From: []Battery{Normal}, Event: EvLevel, Guard: atMost(LowEnter), To: Low},
	{From: []Battery{Low, Critical}, Event: EvLevel, Guard: atLeast(LowExit), To: Normal},
	{From: []Battery{Critical}, Event: EvLevel, Guard: atLeast(CriticalExit), To: Low},
}

// ---- 故障 ----

// Fault は故障の種類。string 型なので、パッケージを変更せずに新しい故障を定義できる。
type Fault string

const (
	MotorFault  Fault = "MOTOR_FAULT"  // 推進系故障
	WeaponFault Fault = "WEAPON_FAULT" // 武装故障
	SensorFault Fault = "SENSOR_FAULT" // センサー故障
)

// FaultSet は同時発生している故障の集合。不変値として扱う（With/Without は新しい集合を返す）。
type FaultSet struct{ m map[Fault]struct{} }

func NewFaultSet(fs ...Fault) FaultSet {
	s := FaultSet{m: map[Fault]struct{}{}}
	for _, f := range fs {
		s.m[f] = struct{}{}
	}
	return s
}

func (s FaultSet) Has(f Fault) bool { _, ok := s.m[f]; return ok }
func (s FaultSet) Len() int         { return len(s.m) }
func (s FaultSet) List() []Fault    { return slices.Sorted(maps.Keys(s.m)) }

func (s FaultSet) With(f Fault) FaultSet {
	c := NewFaultSet(s.List()...)
	c.m[f] = struct{}{}
	return c
}

func (s FaultSet) Without(f Fault) FaultSet {
	c := NewFaultSet(s.List()...)
	delete(c.m, f)
	return c
}

// ---- モジュール ----

// Snapshot はある瞬間の健全性（値のコピー）。
type Snapshot struct {
	Battery Battery
	Faults  FaultSet
}

type Module struct {
	battery *fsm.Machine[Battery, BatteryEvent, int, struct{}]
	faults  FaultSet
}

func New() *Module {
	return &Module{battery: fsm.New(Normal, struct{}{}, BatteryTransitions), faults: NewFaultSet()}
}

// ReportBattery はバッテリー残量(%)を報告する。
func (h *Module) ReportBattery(level int) bool { return h.battery.Send(EvLevel, level) }
func (h *Module) Raise(f Fault)                { h.faults = h.faults.With(f) }
func (h *Module) Clear(f Fault)                { h.faults = h.faults.Without(f) }
func (h *Module) Snapshot() Snapshot           { return Snapshot{Battery: h.battery.State(), Faults: h.faults} }
