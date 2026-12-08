package health

import (
	"slices"
	"testing"
)

func TestBatteryHysteresis(t *testing.T) {
	h := New()
	for _, tc := range []struct {
		level int
		want  Battery
	}{{80, Normal}, {20, Low}, {25, Low}, {30, Normal}, {4, Critical}, {8, Critical}, {12, Low}, {3, Critical}, {50, Normal}} {
		h.ReportBattery(tc.level)
		if got := h.Snapshot().Battery; got != tc.want {
			t.Fatalf("level %d: %s, want %s", tc.level, got, tc.want)
		}
	}
}

func TestFaultSetIsImmutable(t *testing.T) {
	h := New()
	h.Raise(MotorFault)
	before := h.Snapshot()
	h.Raise(WeaponFault)
	h.Clear(MotorFault)
	if !slices.Equal(before.Faults.List(), []Fault{MotorFault}) || !slices.Equal(h.Snapshot().Faults.List(), []Fault{WeaponFault}) {
		t.Fatalf("before=%v now=%v", before.Faults.List(), h.Snapshot().Faults.List())
	}
}
