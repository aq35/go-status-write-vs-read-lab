// compare は同じエッジケースを 4 つの実装（write_status / read_derived × 素朴版 / ガード付き版）に
// 流し、結果を表で出力する。
//
//	go run ./cmd/compare
package main

import (
	"fmt"
	"strings"
	"time"

	rd "github.com/aq35/go-status-write-vs-read-lab/read_derived"
	ws "github.com/aq35/go-status-write-vs-read-lab/write_status"
)

var (
	base     = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	deadline = base.Add(24 * time.Hour)
	h        = func(n int) time.Time { return base.Add(time.Duration(n) * time.Hour) }
)

type ops[R any] struct {
	pay, ship, cancel func(*R, int, time.Time) error
}

// ---- write_status の結果表示 ----
func wsResult(repo *ws.Repository, errs ...error) string {
	o, _ := repo.Get(1)
	s := "Status=" + o.Status
	if o.PaidAt == nil && o.Status == ws.StatusExpired {
		s += ", PaidAt=nil"
	}
	return s + errSuffix(errs)
}

// ---- read_derived の結果表示 ----
func rdResult(repo *rd.Repository, now time.Time, errs ...error) string {
	o, _ := repo.Get(1)
	s := "GetStatus=" + o.GetStatus(now)
	if a := o.Anomalies(); len(a) > 0 {
		s += ", 検出:[" + strings.Join(a, ",") + "]"
	}
	return s + errSuffix(errs)
}

func errSuffix(errs []error) string {
	for _, e := range errs {
		if e != nil {
			return "（拒否）"
		}
	}
	return ""
}

type scenario struct {
	name string
	ws   func(o ops[ws.Repository], guarded bool) string
	rd   func(o ops[rd.Repository]) string
}

func main() {
	wsNaive := ops[ws.Repository]{ws.NaivePay, ws.NaiveShip, ws.NaiveCancel}
	wsGuard := ops[ws.Repository]{ws.Pay, ws.Ship, ws.Cancel}
	rdNaive := ops[rd.Repository]{rd.NaivePay, rd.NaiveShip, rd.NaiveCancel}
	rdGuard := ops[rd.Repository]{rd.Pay, rd.Ship, rd.Cancel}

	scenarios := []scenario{
		{
			name: "1. 支払い直後に期限切れバッチが書き込む",
			ws: func(o ops[ws.Repository], guarded bool) string {
				repo := ws.NewRepository(ws.NewOrder(1, deadline))
				targets := ws.FindExpireTargets(repo, deadline.Add(time.Second))
				err := o.pay(repo, 1, deadline.Add(-time.Second))
				if guarded {
					ws.ApplyExpire(repo, targets, deadline.Add(time.Second))
				} else {
					ws.NaiveApplyExpire(repo, targets)
				}
				return wsResult(repo, err)
			},
			rd: func(o ops[rd.Repository]) string {
				repo := rd.NewRepository(rd.NewOrder(1, deadline))
				_ = rd.ListExpired(repo, deadline.Add(time.Second)) // 読むだけ
				err := o.pay(repo, 1, deadline.Add(-time.Second))
				return rdResult(repo, deadline.Add(time.Second), err)
			},
		},
		{
			name: "2. 期限切れ後(バッチ未実行)の支払い",
			ws: func(o ops[ws.Repository], _ bool) string {
				repo := ws.NewRepository(ws.NewOrder(1, deadline))
				return wsResult(repo, o.pay(repo, 1, deadline.Add(time.Hour)))
			},
			rd: func(o ops[rd.Repository]) string {
				repo := rd.NewRepository(rd.NewOrder(1, deadline))
				return rdResult(repo, deadline.Add(time.Hour), o.pay(repo, 1, deadline.Add(time.Hour)))
			},
		},
		{
			name: "3. キャンセル後の発送",
			ws: func(o ops[ws.Repository], _ bool) string {
				repo := ws.NewRepository(ws.NewOrder(1, deadline))
				_ = o.pay(repo, 1, h(1))
				_ = o.cancel(repo, 1, h(2))
				return wsResult(repo, o.ship(repo, 1, h(3)))
			},
			rd: func(o ops[rd.Repository]) string {
				repo := rd.NewRepository(rd.NewOrder(1, deadline))
				_ = o.pay(repo, 1, h(1))
				_ = o.cancel(repo, 1, h(2))
				return rdResult(repo, h(4), o.ship(repo, 1, h(3)))
			},
		},
		{
			name: "4. 発送後のキャンセル",
			ws: func(o ops[ws.Repository], _ bool) string {
				repo := ws.NewRepository(ws.NewOrder(1, deadline))
				_ = o.pay(repo, 1, h(1))
				_ = o.ship(repo, 1, h(2))
				return wsResult(repo, o.cancel(repo, 1, h(3)))
			},
			rd: func(o ops[rd.Repository]) string {
				repo := rd.NewRepository(rd.NewOrder(1, deadline))
				_ = o.pay(repo, 1, h(1))
				_ = o.ship(repo, 1, h(2))
				return rdResult(repo, h(4), o.cancel(repo, 1, h(3)))
			},
		},
		{
			name: "5. 期限+5h・バッチ未実行時点の表示",
			ws: func(_ ops[ws.Repository], _ bool) string {
				return wsResult(ws.NewRepository(ws.NewOrder(1, deadline)))
			},
			rd: func(_ ops[rd.Repository]) string {
				return rdResult(rd.NewRepository(rd.NewOrder(1, deadline)), deadline.Add(5*time.Hour))
			},
		},
	}

	fmt.Println("| シナリオ | write_status 素朴 | write_status ガード | read_derived 素朴 | read_derived ガード |")
	fmt.Println("|---|---|---|---|---|")
	for _, s := range scenarios {
		fmt.Printf("| %s | %s | %s | %s | %s |\n", s.name,
			s.ws(wsNaive, false), s.ws(wsGuard, true), s.rd(rdNaive), s.rd(rdGuard))
	}
}
