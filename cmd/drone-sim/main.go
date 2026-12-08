// drone-sim はシナリオ A〜C を実行し、各手順の 4 軸の状態と調停後の制御指令を表で出力する。
//
//	go run ./cmd/drone-sim
package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aq35/go-status-write-vs-read-lab/drone"
	"github.com/aq35/go-status-write-vs-read-lab/drone/action"
	"github.com/aq35/go-status-write-vs-read-lab/drone/health"
	"github.com/aq35/go-status-write-vs-read-lab/drone/output"
	"github.com/aq35/go-status-write-vs-read-lab/drone/positioning"
	"github.com/aq35/go-status-write-vs-read-lab/drone/stealth"
)

func main() {
	d := drone.New(drone.Options{})
	flight, weapon, face := &output.MockFlight{}, &output.MockWeapon{}, &output.MockFace{}
	output.Bind(d, output.Controllers{Flight: flight, Weapon: weapon, Face: face})

	steps := []struct {
		name string
		do   func()
	}{
		{"初期状態", func() { d.ReportBattery(90) }},
		{"A: 戦闘 + USER の後方を追尾", func() { d.SendAction(action.Engage); d.Follow(positioning.TargetUser, positioning.Rear) }},
		{"B: 隠密 ON", func() { d.SendStealth(stealth.Enable) }},
		{"C-1: バッテリー低下 (15%)", func() { d.ReportBattery(15) }},
		{"C-2: モーター故障が重複", func() { d.RaiseFault(health.MotorFault) }},
		{"C-3: モーター故障が復旧", func() { d.ClearFault(health.MotorFault) }},
	}

	fmt.Println("| 手順 | 4軸の設定（行動 / 移動 / 隠密 / 電池 / 故障） | 出力: 行動 | 飛行 | 武装 | 表情 | 決めたルール（経路 / 速度 / 表情） |")
	fmt.Println("|---|---|---|---|---|---|---|")
	for _, s := range steps {
		s.do()
		sn, o := d.Snapshot(), d.Output()
		fmt.Printf("| %s | %s / %s / %s / %s / %v | %s | %s, %s | %s (攻撃許可=%v) | %s (LED=%s) | %s / %s / %s |\n",
			s.name,
			sn.Action, words(sn.Position.State, sn.Position.Context.TargetID, sn.Position.Context.Offset), sn.Stealth, sn.Health.Battery, faults(sn.Health.Faults),
			o.Mode, words(o.Flight.Route.Maneuver, o.Flight.Route.TargetID, o.Flight.Route.Offset), o.Flight.Speed,
			weapon.Current, weapon.Current.FireAllowed(),
			o.Face, onOff(face.LEDOn),
			o.Source.Route, o.Source.Speed, o.Source.Face)
	}
}

// words は空でない値を空白区切りで並べる。
func words[A, B, C ~string](a A, b B, c C) string {
	return strings.Join(slices.DeleteFunc([]string{string(a), string(b), string(c)}, func(s string) bool { return s == "" }), " ")
}

func faults(fs health.FaultSet) string {
	if fs.Len() == 0 {
		return "なし"
	}
	s := make([]string, 0, fs.Len())
	for _, f := range fs.List() {
		s = append(s, string(f))
	}
	return strings.Join(s, ",")
}

func onOff(on bool) string {
	return map[bool]string{true: "ON", false: "OFF"}[on]
}
