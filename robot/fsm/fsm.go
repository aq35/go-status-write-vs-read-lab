// Package fsm は「現在の状態 × イベント × ガード条件 → 次の状態」を
// 宣言的なテーブル（[]Transition）で表す汎用ステートマシン。
//
// 状態クラスや状態ごとの関数は存在せず、遷移先はすべてテーブルのデータとして持つ。
package fsm

// Transition は遷移テーブルの 1 行。
//   - Guard が nil なら常に成立する。
//   - 同じ From × Event に複数行あるときは、テーブルの上から最初にガードが成立した行が使われる。
type Transition[S, E comparable, C any] struct {
	From  S
	Event E
	Guard func(ctx C) bool
	To    S
}

// Machine は 1 つの直交状態を管理する。C はガード条件に渡すコンテキストの型。
type Machine[S, E comparable, C any] struct {
	state S
	table []Transition[S, E, C]
}

// New は初期状態と遷移テーブルからステートマシンを作る。
func New[S, E comparable, C any](initial S, table []Transition[S, E, C]) *Machine[S, E, C] {
	return &Machine[S, E, C]{state: initial, table: table}
}

// State は現在の状態を返す。
func (m *Machine[S, E, C]) State() S { return m.state }

// find はテーブルから成立する遷移を探す。
func (m *Machine[S, E, C]) find(ev E, ctx C) (Transition[S, E, C], bool) {
	for _, t := range m.table {
		if t.From == m.state && t.Event == ev && (t.Guard == nil || t.Guard(ctx)) {
			return t, true
		}
	}
	return Transition[S, E, C]{}, false
}

// Can はイベントが現在の状態で受理されるかを返す（状態は変えない）。
func (m *Machine[S, E, C]) Can(ev E, ctx C) bool {
	_, ok := m.find(ev, ctx)
	return ok
}

// Fire はイベントを適用する。受理されて遷移したら true。
// 該当行がなければ何もしない（不正なイベントは無視される）。
func (m *Machine[S, E, C]) Fire(ev E, ctx C) bool {
	t, ok := m.find(ev, ctx)
	if ok {
		m.state = t.To
	}
	return ok
}
