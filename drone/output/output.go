// Package output は副作用層。調停器の ControlOutput を受け取って実行する 3 つのコントローラーの
// インターフェースと、Drone の出力変化を各コントローラーへ配る Bind を提供する。
// 依存の向きは output → drone → arbiter の一方向で、判定ロジックは output を知らない。
package output

import (
	"github.com/aq35/go-status-write-vs-read-lab/drone"
	"github.com/aq35/go-status-write-vs-read-lab/drone/arbiter"
)

// FlightController は速度制限と移動目標を制御する（実機ではフライトコントローラー）。
type FlightController interface {
	ExecuteFlight(arbiter.FlightCommand)
}

// WeaponController は攻撃許可・迎撃モードを制御する。
type WeaponController interface {
	ExecuteWeapon(arbiter.WeaponMode)
}

// FaceDisplayController は表情アニメーションと LED 消灯を制御する。
type FaceDisplayController interface {
	ExecuteFace(arbiter.Expression)
}

type Controllers struct {
	Flight FlightController
	Weapon WeaponController
	Face   FaceDisplayController
}

// route は「出力のどの部分が変わったら、どのコントローラーを呼ぶか」の 1 行。
type route struct {
	changed func(prev, next arbiter.ControlOutput) bool
	apply   func(arbiter.ControlOutput)
}

func (c Controllers) routes() []route {
	return []route{
		{func(p, n arbiter.ControlOutput) bool { return p.Flight != n.Flight }, func(o arbiter.ControlOutput) { c.Flight.ExecuteFlight(o.Flight) }},
		{func(p, n arbiter.ControlOutput) bool { return p.Weapon != n.Weapon }, func(o arbiter.ControlOutput) { c.Weapon.ExecuteWeapon(o.Weapon) }},
		{func(p, n arbiter.ControlOutput) bool { return p.Face != n.Face }, func(o arbiter.ControlOutput) { c.Face.ExecuteFace(o.Face) }},
	}
}

// Bind はコントローラーを Drone に接続する。現在の指令をすぐ実行し、以降は変わった部分だけを実行する。
func Bind(d *drone.Drone, c Controllers) (unbind func()) {
	rs := c.routes()
	for _, r := range rs {
		r.apply(d.Output())
	}
	return d.Subscribe(func(prev, next arbiter.ControlOutput) {
		for _, r := range rs {
			if r.changed(prev, next) {
				r.apply(next)
			}
		}
	})
}
