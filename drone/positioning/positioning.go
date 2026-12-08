// Package positioning は直交軸②「移動・ポジショニング」。他の軸の状態は一切知らない。
package positioning

import "github.com/aq35/go-status-write-vs-read-lab/drone/fsm"

type State string

const (
	Follow State = "FOLLOW"  // 対象追尾
	Hold   State = "HOLD"    // 定点維持（ホバリング）
	GoHome State = "GO_HOME" // 帰還移動
)

// Offset は追尾対象に対する相対位置。
type Offset string

const (
	Rear   Offset = "REAR"   // 殿（しんがり）・後方
	Center Offset = "CENTER" // 真上・中央
	Front  Offset = "FRONT"  // 前方
)

// TargetUser は護衛対象（帰還先）のユーザー。
const TargetUser = "USER"

// Context は拡張データ（追尾対象と相対位置）。
type Context struct {
	TargetID string
	Offset   Offset
}

type Event string

const (
	EvFollow Event = "FOLLOW"
	EvHold   Event = "HOLD"
	EvGoHome Event = "GO_HOME"
)

// Transition は遷移テーブルの 1 行。ペイロードは命令で指定された Context。
type Transition = fsm.Rule[State, Event, Context, Context]

func hasTarget(_ Context, cmd Context) bool { return cmd.TargetID != "" }
func take(_ Context, cmd Context) Context   { return cmd }
func reset(Context, Context) Context        { return Context{} }
func homeTo(_ Context, cmd Context) Context { return Context{TargetID: cmd.TargetID} }

// Transitions は標準の遷移テーブル。どの状態からでも命令に従う。
var Transitions = []Transition{
	{Event: EvFollow, Guard: hasTarget, To: Follow, Assign: take},
	{Event: EvHold, To: Hold, Assign: reset},
	{Event: EvGoHome, Guard: hasTarget, To: GoHome, Assign: homeTo},
}

// Snapshot はある瞬間の状態（値のコピー）。
type Snapshot struct {
	State   State
	Context Context
}

type Module struct {
	m *fsm.Machine[State, Event, Context, Context]
}

// New は HOLD から始まるモジュールを作る。table が nil なら Transitions を使う。
func New(table []Transition) *Module {
	if table == nil {
		table = Transitions
	}
	return &Module{m: fsm.New(Hold, Context{}, table)}
}

func (p *Module) Follow(target string, offset Offset) bool {
	return p.m.Send(EvFollow, Context{TargetID: target, Offset: offset})
}
func (p *Module) Hold() bool                { return p.m.Send(EvHold, Context{}) }
func (p *Module) GoHome(target string) bool { return p.m.Send(EvGoHome, Context{TargetID: target}) }
func (p *Module) Snapshot() Snapshot        { return Snapshot{State: p.m.State(), Context: p.m.Ext()} }
