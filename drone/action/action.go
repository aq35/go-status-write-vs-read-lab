// Package action は直交軸①「行動モード」。他の軸の状態は一切知らない。
package action

import "github.com/aq35/go-status-write-vs-read-lab/drone/fsm"

type Mode string

const (
	Search Mode = "SEARCH" // 探索
	Combat Mode = "COMBAT" // 戦闘
	Return Mode = "RETURN" // 帰還
)

type Event string

const (
	Engage    Event = "ENGAGE"    // 交戦開始
	Disengage Event = "DISENGAGE" // 交戦終了
	Recall    Event = "RECALL"    // 帰還命令
	Resume    Event = "RESUME"    // 任務再開
)

// Transition は行動モードの遷移テーブルの 1 行。
type Transition = fsm.Rule[Mode, Event, struct{}, struct{}]

// Transitions は標準の遷移テーブル。
var Transitions = []Transition{
	{From: []Mode{Search}, Event: Engage, To: Combat},
	{From: []Mode{Combat}, Event: Disengage, To: Search},
	{From: []Mode{Search, Combat}, Event: Recall, To: Return},
	{From: []Mode{Return}, Event: Resume, To: Search},
}

// Module は行動モードの状態を持つ。状態は Send でのみ変わる。
type Module struct {
	m *fsm.Machine[Mode, Event, struct{}, struct{}]
}

// New は SEARCH から始まるモジュールを作る。table が nil なら Transitions を使う。
func New(table []Transition) *Module {
	if table == nil {
		table = Transitions
	}
	return &Module{m: fsm.New(Search, struct{}{}, table)}
}

func (a *Module) Send(ev Event) bool { return a.m.Send(ev, struct{}{}) }
func (a *Module) State() Mode        { return a.m.State() }
