// Package effects は副作用（表情の描画・モーター制御）を担う。
// robot パッケージの状態変化を購読して動くだけで、遷移の判定は一切しない。
// 依存の向きは effects → robot の一方向で、robot は effects を知らない。
package effects

import "github.com/aq35/go-status-write-vs-read-lab/robot"

// Display は表情を描画する画面（実機ではディスプレイドライバ）。
type Display interface {
	ShowExpression(robot.Expression)
}

// Motor は駆動系（実機ではモータードライバ）。
type Motor interface {
	Drive()
	Stop()
}

// AttachFace は表情コントローラーを接続する。現在の表情をすぐに描画し、
// 以降は調停結果の表情が変わったときだけ描画する。
func AttachFace(r *robot.Robot, d Display) (detach func()) {
	d.ShowExpression(r.State().Decision.Expression)
	return r.Subscribe(func(prev, next robot.State) {
		if prev.Decision.Expression != next.Decision.Expression {
			d.ShowExpression(next.Decision.Expression)
		}
	})
}

// AttachMotor はモーターコントローラーを接続する。
// タスクが MOVING に入ったら駆動し、MOVING から出たら（到着でも強制停止でも）停止する。
func AttachMotor(r *robot.Robot, m Motor) (detach func()) {
	return r.Subscribe(func(prev, next robot.State) {
		wasMoving, isMoving := prev.Task == robot.TaskMoving, next.Task == robot.TaskMoving
		if !wasMoving && isMoving {
			m.Drive()
		}
		if wasMoving && !isMoving {
			m.Stop()
		}
	})
}
