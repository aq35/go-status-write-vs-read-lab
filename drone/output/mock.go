package output

import "github.com/aq35/go-status-write-vs-read-lab/drone/arbiter"

// 以下はテスト・シミュレーション用のモック。受け取った指令を記録し、実機の状態を模倣する。

// MockFlight は飛行指令を記録する。
type MockFlight struct {
	History []arbiter.FlightCommand
	Current arbiter.FlightCommand
}

func (m *MockFlight) ExecuteFlight(c arbiter.FlightCommand) {
	m.History = append(m.History, c)
	m.Current = c
}

// SpeedLimited は速度制限（静音・着陸降下）がかかっているか。
func (m *MockFlight) SpeedLimited() bool { return m.Current.Speed != arbiter.SpeedNormal }

// MockWeapon は武装指令を記録する。
type MockWeapon struct {
	History []arbiter.WeaponMode
	Current arbiter.WeaponMode
}

func (m *MockWeapon) ExecuteWeapon(w arbiter.WeaponMode) {
	m.History = append(m.History, w)
	m.Current = w
}

// MockFace は表情指令を記録し、LED の点灯状態と再生中のアニメーションを模倣する。
type MockFace struct {
	History []arbiter.Expression
	LEDOn   bool
	Playing arbiter.Expression // LED 消灯中は最後に再生していた表情を保持しない
}

func (m *MockFace) ExecuteFace(e arbiter.Expression) {
	m.History = append(m.History, e)
	m.LEDOn = e != arbiter.FaceLEDOff
	m.Playing = ""
	if m.LEDOn {
		m.Playing = e
	}
}
