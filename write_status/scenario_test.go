package write_status

import (
	"errors"
	"testing"
	"time"
)

var (
	base     = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	deadline = base.Add(24 * time.Hour)
)

func newRepo() *Repository { return NewRepository(NewOrder(1, deadline)) }

func mustGet(t *testing.T, repo *Repository) Order {
	t.Helper()
	o, err := repo.Get(1)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// ---------------------------------------------------------------------------
// エッジケース1: 支払い済みなのに期限切れバッチが走ってしまった
//   期限直前(deadline-1s)に決済完了。決済コールバックの DB 反映が遅れ、
//   バッチの対象抽出(deadline+1s)より後、バッチの書き込みより前に反映された。
// ---------------------------------------------------------------------------

func TestNaive_ExpireBatchAfterPayment_BUG(t *testing.T) {
	repo := newRepo()

	targets := FindExpireTargets(repo, deadline.Add(time.Second)) // バッチ: 対象抽出
	if err := NaivePay(repo, 1, deadline.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	NaiveApplyExpire(repo, targets) // バッチ: 古いスナップショットで Save

	o := mustGet(t, repo)
	// BUG: 支払ったのに expired。しかも PaidAt まで nil に巻き戻され、支払いの事実が消えた。
	if o.Status != StatusExpired || o.PaidAt != nil {
		t.Fatalf("bug not reproduced: %+v", o)
	}
	t.Logf("BUG再現: Status=%s PaidAt=%v（支払い記録が消失）", o.Status, o.PaidAt)
}

func TestGuarded_ExpireBatchAfterPayment(t *testing.T) {
	repo := newRepo()

	targets := FindExpireTargets(repo, deadline.Add(time.Second))
	if err := Pay(repo, 1, deadline.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if n := ApplyExpire(repo, targets, deadline.Add(time.Second)); n != 0 {
		t.Fatalf("expired %d orders, want 0", n)
	}
	if o := mustGet(t, repo); o.Status != StatusPaid || o.PaidAt == nil {
		t.Fatalf("got %+v", o)
	}
}

// ---------------------------------------------------------------------------
// エッジケース2: 期限切れ後の支払い
// ---------------------------------------------------------------------------

// 2a. 期限は過ぎたがバッチはまだ走っていない
func TestNaive_PayAfterDeadlineBeforeBatch_BUG(t *testing.T) {
	repo := newRepo()
	if err := NaivePay(repo, 1, deadline.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// BUG: 期限切れの注文が支払い済みになる
	if o := mustGet(t, repo); o.Status != StatusPaid {
		t.Fatalf("bug not reproduced: %+v", o)
	}
}

func TestGuarded_PayAfterDeadlineBeforeBatch(t *testing.T) {
	repo := newRepo()
	err := Pay(repo, 1, deadline.Add(time.Hour))
	if !errors.Is(err, ErrPaymentDeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	// 拒否はできるが、Status は依然 pending_payment のまま（エッジケース5参照）
	if o := mustGet(t, repo); o.Status != StatusPendingPayment {
		t.Fatalf("got %+v", o)
	}
}

// 2b. バッチで expired になった後の支払い
func TestNaive_PayAfterExpired_BUG(t *testing.T) {
	repo := newRepo()
	NaiveExpireUnpaidBatch(repo, deadline.Add(time.Minute))
	if err := NaivePay(repo, 1, deadline.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// BUG: expired が paid で上書きされ、期限切れだった事実が消える
	if o := mustGet(t, repo); o.Status != StatusPaid {
		t.Fatalf("bug not reproduced: %+v", o)
	}
}

func TestGuarded_PayAfterExpired(t *testing.T) {
	repo := newRepo()
	ExpireUnpaidBatch(repo, deadline.Add(time.Minute))
	if err := Pay(repo, 1, deadline.Add(time.Hour)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v", err)
	}
}

// ---------------------------------------------------------------------------
// エッジケース3: キャンセル後の発送
// ---------------------------------------------------------------------------

func TestNaive_ShipAfterCancel_BUG(t *testing.T) {
	repo := newRepo()
	_ = NaivePay(repo, 1, base.Add(time.Hour))
	_ = NaiveCancel(repo, 1, base.Add(2*time.Hour))
	_ = NaiveShip(repo, 1, base.Add(3*time.Hour))

	o := mustGet(t, repo)
	// BUG: Status は shipped。キャンセルは Status 上から消える（CanceledAt と Status が矛盾）
	if o.Status != StatusShipped || o.CanceledAt == nil {
		t.Fatalf("bug not reproduced: %+v", o)
	}
}

func TestGuarded_ShipAfterCancel(t *testing.T) {
	repo := newRepo()
	_ = Pay(repo, 1, base.Add(time.Hour))
	_ = Cancel(repo, 1, base.Add(2*time.Hour))
	if err := Ship(repo, 1, base.Add(3*time.Hour)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v", err)
	}
	if o := mustGet(t, repo); o.Status != StatusCanceled || o.ShippedAt != nil {
		t.Fatalf("got %+v", o)
	}
}

// ---------------------------------------------------------------------------
// エッジケース4: 発送後のキャンセル
// ---------------------------------------------------------------------------

func TestNaive_CancelAfterShip_BUG(t *testing.T) {
	repo := newRepo()
	_ = NaivePay(repo, 1, base.Add(time.Hour))
	_ = NaiveShip(repo, 1, base.Add(2*time.Hour))
	_ = NaiveCancel(repo, 1, base.Add(3*time.Hour))

	// BUG: 荷物は出ているのに canceled
	if o := mustGet(t, repo); o.Status != StatusCanceled || o.ShippedAt == nil {
		t.Fatalf("bug not reproduced: %+v", o)
	}
}

func TestGuarded_CancelAfterShip(t *testing.T) {
	repo := newRepo()
	_ = Pay(repo, 1, base.Add(time.Hour))
	_ = Ship(repo, 1, base.Add(2*time.Hour))
	if err := Cancel(repo, 1, base.Add(3*time.Hour)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v", err)
	}
}

// ---------------------------------------------------------------------------
// エッジケース5: 期限を過ぎたがバッチ未実行の間に読まれる Status
//   ガード付きでも解決できない（書き込み側の対策では Read のずれは消せない）。
// ---------------------------------------------------------------------------

func TestGuarded_StatusIsStaleUntilBatchRuns_LIMITATION(t *testing.T) {
	repo := newRepo()
	// 期限から 5 時間経過。バッチは 1 日 1 回なのでまだ走っていない。
	o := mustGet(t, repo)
	if o.Status != StatusPendingPayment {
		t.Fatalf("got %+v", o)
	}
	t.Logf("限界: deadline+5h 時点でも Status=%s（画面には『お支払い待ち』と表示される）", o.Status)

	ExpireUnpaidBatch(repo, deadline.Add(5*time.Hour))
	if o := mustGet(t, repo); o.Status != StatusExpired {
		t.Fatalf("got %+v", o)
	}
}
