// Package drone は自律型ドローンの戦術・行動・表情制御。
//
// 4 つの直交軸（行動モード・ポジショニング・隠密・健全性）を独立したモジュールとして持ち、
// どれかが変わるたびにスナップショットを調停器（arbiter.Arbitrate）に渡して ControlOutput を求め、
// 変化があれば購読者（drone/output のコントローラー）に通知する。
//
// このパッケージは判定だけを行い、飛行・武装・表示の副作用は持たない。
// 軸どうしは互いを知らず、軸をまたぐ判断はすべて調停器のルール表に集まっている。
package drone

import (
	"slices"

	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/arbiter"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

// Options はルール表や遷移表の差し替え（拡張）用。ゼロ値なら標準のものを使う。
type Options struct {
	Rules             []arbiter.Rule
	ActionTransitions []action.Transition
}

// Listener は ControlOutput の変化の購読者。prev と next が異なるときだけ呼ばれる。
type Listener func(prev, next arbiter.ControlOutput)

type subscriber struct {
	id int
	fn Listener
}

type Drone struct {
	action   *action.Module
	position *positioning.Module
	stealth  *stealth.Module
	health   *health.Module

	rules  []arbiter.Rule
	out    arbiter.ControlOutput
	subs   []subscriber
	nextID int
}

func New(opts Options) *Drone {
	rules := opts.Rules
	if rules == nil {
		rules = arbiter.DefaultRules()
	}
	d := &Drone{
		action:   action.New(opts.ActionTransitions),
		position: positioning.New(nil),
		stealth:  stealth.New(),
		health:   health.New(),
		rules:    rules,
	}
	d.out = arbiter.Arbitrate(d.Snapshot(), d.rules)
	return d
}

// Snapshot は 4 軸の現在の状態（設定・事実）を返す。調停による上書き前の値。
func (d *Drone) Snapshot() arbiter.Snapshot {
	return arbiter.Snapshot{
		Action:   d.action.State(),
		Position: d.position.Snapshot(),
		Stealth:  d.stealth.State(),
		Health:   d.health.Snapshot(),
	}
}

// Output は現在の制御指令（調停後の値）を返す。
func (d *Drone) Output() arbiter.ControlOutput { return d.out }

// Subscribe は ControlOutput の変化を購読する。購読者は登録順に呼ばれる。
func (d *Drone) Subscribe(l Listener) (unsubscribe func()) {
	id := d.nextID
	d.nextID++
	d.subs = append(d.subs, subscriber{id, l})
	return func() { d.subs = slices.DeleteFunc(d.subs, func(s subscriber) bool { return s.id == id }) }
}

// ---- 各軸への入力。どれも「その軸の状態を変える → 調停し直す」だけ ----

func (d *Drone) SendAction(ev action.Event) bool   { return d.commit(d.action.Send(ev)) }
func (d *Drone) SendStealth(ev stealth.Event) bool { return d.commit(d.stealth.Send(ev)) }

func (d *Drone) Follow(target string, offset positioning.Offset) bool {
	return d.commit(d.position.Follow(target, offset))
}
func (d *Drone) Hold() bool                { return d.commit(d.position.Hold()) }
func (d *Drone) GoHome(target string) bool { return d.commit(d.position.GoHome(target)) }

func (d *Drone) ReportBattery(level int)   { d.commit(d.health.ReportBattery(level)) }
func (d *Drone) RaiseFault(f health.Fault) { d.health.Raise(f); d.commit(true) }
func (d *Drone) ClearFault(f health.Fault) { d.health.Clear(f); d.commit(true) }

// commit は調停し直し、出力が変わっていれば購読者に通知する。引数 accepted をそのまま返す。
func (d *Drone) commit(accepted bool) bool {
	prev, next := d.out, arbiter.Arbitrate(d.Snapshot(), d.rules)
	if prev == next {
		return accepted
	}
	d.out = next
	for _, s := range slices.Clone(d.subs) {
		s.fn(prev, next)
	}
	return accepted
}
