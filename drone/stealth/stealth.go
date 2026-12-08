// Package stealth は直交軸③「隠密修飾子」。他の軸の状態は一切知らない。
package stealth

import "github.com/aq35/go-status-write-vs-read-lab/drone/fsm"

type State string

const (
	Normal  State = "NORMAL"
	Stealth State = "STEALTH"
)

type Event string

const (
	Enable  Event = "ENABLE"
	Disable Event = "DISABLE"
)

type Transition = fsm.Rule[State, Event, struct{}, struct{}]

var Transitions = []Transition{
	{From: []State{Normal}, Event: Enable, To: Stealth},
	{From: []State{Stealth}, Event: Disable, To: Normal},
}

type Module struct {
	m *fsm.Machine[State, Event, struct{}, struct{}]
}

func New() *Module                   { return &Module{m: fsm.New(Normal, struct{}{}, Transitions)} }
func (s *Module) Send(ev Event) bool { return s.m.Send(ev, struct{}{}) }
func (s *Module) State() State       { return s.m.State() }
