// Package fsm は宣言的なテーブル駆動ステートマシン。
//
// 遷移は「現在の状態 × イベント × ガード条件 → 次の状態」を表す Rule の並びとして定義する。
// 状態ごとのクラスや関数は存在せず、遷移先はすべてテーブルのデータとして持つ。
// 拡張データ（例: 追尾対象）は Assign で遷移と同時に更新する。
package fsm

import "slices"

// Rule は遷移テーブルの 1 行。
//   - From が空なら、どの状態からでも遷移できる。
//   - Guard が nil なら常に成立する。引数は現在の拡張データとイベントのペイロード。
//   - Assign が nil なら拡張データは変わらない。
//   - 同じイベントに複数行あるときは、上から最初に成立した行が使われる。
type Rule[S, E comparable, P, X any] struct {
	From   []S
	Event  E
	Guard  func(ext X, payload P) bool
	To     S
	Assign func(ext X, payload P) X
}

// Machine は 1 つの直交軸の状態と拡張データを持つ。
type Machine[S, E comparable, P, X any] struct {
	state S
	ext   X
	rules []Rule[S, E, P, X]
}

func New[S, E comparable, P, X any](initial S, ext X, rules []Rule[S, E, P, X]) *Machine[S, E, P, X] {
	return &Machine[S, E, P, X]{state: initial, ext: ext, rules: rules}
}

func (m *Machine[S, E, P, X]) State() S { return m.state }
func (m *Machine[S, E, P, X]) Ext() X   { return m.ext }

// Send はイベントを適用する。成立する行があれば遷移して true、なければ何もせず false。
func (m *Machine[S, E, P, X]) Send(ev E, payload P) bool {
	for _, r := range m.rules {
		if r.Event != ev || !from(r.From, m.state) || (r.Guard != nil && !r.Guard(m.ext, payload)) {
			continue
		}
		if r.Assign != nil {
			m.ext = r.Assign(m.ext, payload)
		}
		m.state = r.To
		return true
	}
	return false
}

func from[S comparable](states []S, s S) bool { return len(states) == 0 || slices.Contains(states, s) }
