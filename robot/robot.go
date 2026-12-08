// Package robot はロボットのタスク・バッテリー・故障の状態管理と、優先度調停を行う。
//
// このパッケージは判定ロジックだけを持ち、モーター制御や表情描画などの副作用は持たない。
// 副作用は Subscribe で状態変化を購読する側（robot/effects）が行う。
package robot

import (
	"slices"

	"github.com/aq35/go-status-write-vs-read-lab/robot/fsm"
)

// State は購読者に通知される状態（直交状態のスナップショット + 調停結果）。
type State struct {
	Snapshot
	Decision Decision
}

func (s State) Equal(o State) bool {
	return s.Snapshot.Equal(o.Snapshot) && s.Decision.Equal(o.Decision)
}

// Listener は状態変化の購読者。prev と next が異なるときだけ呼ばれる。
type Listener func(prev, next State)

type subscriber struct {
	id int
	fn Listener
}

// Robot は 3 つの直交状態を持ち、変化のたびに Arbiter で調停して購読者に通知する。
// 購読者は登録順に呼ばれる。
type Robot struct {
	task    *fsm.Machine[TaskState, TaskEvent, Restrictions]
	battery *fsm.Machine[BatteryState, BatteryEvent, int]
	faults  FaultSet

	rules       []Rule
	inhibitions []Inhibition
	state       State
	listeners   []subscriber
	nextID      int
}

// New は優先度ルール表を指定してロボットを作る。rules が nil なら DefaultRules を使う。
func New(rules []Rule) *Robot {
	if rules == nil {
		rules = DefaultRules()
	}
	r := &Robot{
		task:        fsm.New(TaskIdle, TaskTransitions),
		battery:     fsm.New(BatteryNormal, BatteryTransitions),
		faults:      NewFaultSet(),
		rules:       rules,
		inhibitions: TaskInhibitions,
	}
	r.state = r.evaluate()
	return r
}

// State は現在の状態を返す。
func (r *Robot) State() State { return r.state }

// Subscribe は状態変化を購読する。戻り値の関数で購読を解除する。
func (r *Robot) Subscribe(l Listener) (unsubscribe func()) {
	id := r.nextID
	r.nextID++
	r.listeners = append(r.listeners, subscriber{id: id, fn: l})
	return func() {
		r.listeners = slices.DeleteFunc(r.listeners, func(s subscriber) bool { return s.id == id })
	}
}

// SendTask はタスクイベントを送る。現在の行動制限で禁止されていれば受理されず false。
func (r *Robot) SendTask(ev TaskEvent) bool {
	ok := r.task.Fire(ev, r.state.Decision.Restrictions)
	r.commit()
	return ok
}

// ReportBattery はバッテリー残量(%)を報告する。
func (r *Robot) ReportBattery(level int) {
	r.battery.Fire(EvBatteryLevel, level)
	r.commit()
}

// RaiseFault は故障の発生を報告する。
func (r *Robot) RaiseFault(f Fault) {
	r.faults = r.faults.With(f)
	r.commit()
}

// ClearFault は故障の復旧を報告する。
func (r *Robot) ClearFault(f Fault) {
	r.faults = r.faults.Without(f)
	r.commit()
}

func (r *Robot) snapshot() Snapshot {
	return Snapshot{Task: r.task.State(), Battery: r.battery.State(), Faults: r.faults}
}

// evaluate は調停し、行動制限で禁止されたタスクを強制終了させる。
// 強制終了でタスクが変わると通常時の表情も変わるので、安定するまで繰り返す。
// 制限は故障とバッテリーだけで決まり、タスクを止めても新たな制限は生まれないので必ず収束する。
func (r *Robot) evaluate() State {
	for {
		s := r.snapshot()
		d := Arbitrate(s, r.rules)
		if !r.applyInhibitions(d.Restrictions) {
			return State{Snapshot: s, Decision: d}
		}
	}
}

// applyInhibitions は禁止されている行動のイベントを送る。1 つでも遷移したら true。
func (r *Robot) applyInhibitions(rs Restrictions) bool {
	changed := false
	for _, in := range r.inhibitions {
		if in.Denied(rs) && r.task.Fire(in.Event, rs) {
			changed = true
		}
	}
	return changed
}

func (r *Robot) commit() {
	prev, next := r.state, r.evaluate()
	if prev.Equal(next) {
		return
	}
	r.state = next
	// 購読者の中で Robot を操作しても通知中のスライスが壊れないようにコピーしてから通知する
	for _, s := range slices.Clone(r.listeners) {
		s.fn(prev, next)
	}
}
