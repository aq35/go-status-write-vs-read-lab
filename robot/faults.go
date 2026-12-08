package robot

import (
	"maps"
	"slices"
)

// Fault はハードウェア故障の種類。string 型なので、パッケージを変更せずに新しい故障を定義できる。
type Fault string

const (
	MotorError  Fault = "MOTOR_ERROR"
	CameraError Fault = "CAMERA_ERROR"
)

// FaultSet は同時に発生している故障の集合（不変値として扱う）。
// With / Without は新しい集合を返し、元の集合は変更しない。
type FaultSet struct{ m map[Fault]struct{} }

func NewFaultSet(fs ...Fault) FaultSet {
	s := FaultSet{m: make(map[Fault]struct{}, len(fs))}
	for _, f := range fs {
		s.m[f] = struct{}{}
	}
	return s
}

func (s FaultSet) Has(f Fault) bool { _, ok := s.m[f]; return ok }
func (s FaultSet) Len() int         { return len(s.m) }

func (s FaultSet) With(f Fault) FaultSet {
	c := FaultSet{m: maps.Clone(s.m)}
	if c.m == nil {
		c.m = map[Fault]struct{}{}
	}
	c.m[f] = struct{}{}
	return c
}

func (s FaultSet) Without(f Fault) FaultSet {
	c := FaultSet{m: maps.Clone(s.m)}
	delete(c.m, f)
	return c
}

// List は故障を名前順で返す。
func (s FaultSet) List() []Fault { return slices.Sorted(maps.Keys(s.m)) }

func (s FaultSet) Equal(o FaultSet) bool { return slices.Equal(s.List(), o.List()) }
