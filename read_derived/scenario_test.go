package read_derived

import (
	"errors"
	"slices"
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
//   read_derived には Status を書き換えるバッチが存在しない。
//   副作用（通知等）のための読み取りバッチと競合させても、支払い事実は消えない。
// ---------------------------------------------------------------------------

func TestNaive_ExpireBatchAfterPayment(t *testing.T) {
	repo := newRepo()

	// 期限切れ一覧の抽出（読み取りのみ）
	expired := ListExpired(repo, deadline.Add(time.Second))
	if len(expired) != 1 {
		t.Fatalf("expired = %d", len(expired))
	}
	// 抽出後に、期限直前の決済が反映される
	if err := NaivePay(repo, 1, deadline.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}

	// 書き込むものが無いので、支払いは失われない
	o := mustGet(t, repo)
	if got := o.GetStatus(deadline.Add(time.Second)); got != StatusPaid {
		t.Fatalf("status = %s", got)
	}
	// 注意: 抽出済みの一覧(expired)は古い。これで「期限切れメール」を送ると誤送信になる。
	// 副作用を伴う処理は、実行直前に GetStatus を再評価する必要がある（ここは write_status と同じ）。
}

// ---------------------------------------------------------------------------
// エッジケース2: 期限切れ後の支払い
// ---------------------------------------------------------------------------

func TestNaive_PayAfterDeadline_BUG(t *testing.T) {
	repo := newRepo()
	if err := NaivePay(repo, 1, deadline.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	o := mustGet(t, repo)
	// BUG: ガードが無いので支払いを受け付けてしまう
	if got := o.GetStatus(deadline.Add(time.Hour)); got != StatusPaid {
		t.Fatalf("bug not reproduced: %s", got)
	}
	// ただし事実（PaidAt > PaymentDeadline）が残るので後から検出できる
	if !slices.Contains(o.Anomalies(), "支払期限後に支払いが記録されている") {
		t.Fatalf("anomaly not detected: %v", o.Anomalies())
	}
	// 期限切れだった過去も再現できる
	if got := o.GetStatus(deadline.Add(time.Minute)); got != StatusExpired {
		t.Fatalf("past status = %s", got)
	}
}

func TestGuarded_PayAfterDeadline(t *testing.T) {
	repo := newRepo()
	// バッチの実行有無に関係なく、GetStatus が expired を返すので拒否される
	if err := Pay(repo, 1, deadline.Add(time.Hour)); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err = %v", err)
	}
	if got := mustGet(t, repo).GetStatus(deadline.Add(time.Hour)); got != StatusExpired {
		t.Fatalf("status = %s", got)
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
	// BUG: 発送されてしまった（ステータスは優先度により canceled と表示）
	if got := o.GetStatus(base.Add(4 * time.Hour)); got != StatusCanceled {
		t.Fatalf("status = %s", got)
	}
	// 両方の事実が残るので、矛盾を検出できる
	if !slices.Contains(o.Anomalies(), "キャンセルと発送が両方記録されている") {
		t.Fatalf("anomaly not detected: %v", o.Anomalies())
	}
}

func TestGuarded_ShipAfterCancel(t *testing.T) {
	repo := newRepo()
	_ = Pay(repo, 1, base.Add(time.Hour))
	_ = Cancel(repo, 1, base.Add(2*time.Hour))
	if err := Ship(repo, 1, base.Add(3*time.Hour)); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err = %v", err)
	}
	if o := mustGet(t, repo); o.ShippedAt != nil {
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

	o := mustGet(t, repo)
	// BUG: 荷物は出ているのに canceled 表示
	if got := o.GetStatus(base.Add(4 * time.Hour)); got != StatusCanceled {
		t.Fatalf("status = %s", got)
	}
	if len(o.Anomalies()) == 0 {
		t.Fatal("anomaly not detected")
	}
	// キャンセル前は shipped だったことも再現できる
	if got := o.GetStatus(base.Add(150 * time.Minute)); got != StatusShipped {
		t.Fatalf("past status = %s", got)
	}
}

func TestGuarded_CancelAfterShip(t *testing.T) {
	repo := newRepo()
	_ = Pay(repo, 1, base.Add(time.Hour))
	_ = Ship(repo, 1, base.Add(2*time.Hour))
	if err := Cancel(repo, 1, base.Add(3*time.Hour)); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err = %v", err)
	}
}

// ---------------------------------------------------------------------------
// エッジケース5: 期限を過ぎた直後に読まれるステータス
//   バッチを待たず、Read した瞬間に正しく expired になる。
// ---------------------------------------------------------------------------

func TestStatusIsExpiredImmediately(t *testing.T) {
	o := mustGet(t, newRepo())
	if got := o.GetStatus(deadline.Add(-time.Nanosecond)); got != StatusPendingPayment {
		t.Fatalf("status = %s", got)
	}
	if got := o.GetStatus(deadline); got != StatusExpired {
		t.Fatalf("status = %s", got)
	}
}

// 正常系 + 任意時点のステータス再現
func TestGetStatus_Timeline(t *testing.T) {
	repo := newRepo()
	for _, step := range []func() error{
		func() error { return Pay(repo, 1, base.Add(1*time.Hour)) },
		func() error { return Ship(repo, 1, base.Add(2*time.Hour)) },
		func() error { return Deliver(repo, 1, base.Add(30*time.Hour)) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	o := mustGet(t, repo)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{base, StatusPendingPayment},
		{base.Add(90 * time.Minute), StatusPaid},
		{base.Add(25 * time.Hour), StatusShipped}, // 期限後でも支払い済みなので expired にならない
		{base.Add(31 * time.Hour), StatusDelivered},
	} {
		if got := o.GetStatus(tc.at); got != tc.want {
			t.Errorf("GetStatus(%v) = %s, want %s", tc.at, got, tc.want)
		}
	}
	if a := o.Anomalies(); len(a) != 0 {
		t.Errorf("unexpected anomalies: %v", a)
	}
}
