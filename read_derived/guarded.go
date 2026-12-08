package read_derived

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// ---------------------------------------------------------------------------
// ガード付き実装（v2）: エッジケースを踏んだあとに修正した版。
//
// 必要になった対策:
//   1. 各処理の事前条件を「GetStatus(now) が〇〇であること」として書く
//   2. 最新行に対して Update する
//
// 期限切れ判定は GetStatus に一元化されているので、支払い処理に
// 期限ロジックを重複して書く必要はない。期限切れバッチも不要。
// ---------------------------------------------------------------------------

var ErrInvalidOperation = errors.New("operation not allowed in current status")

// require は「現在のステータスが allowed のいずれかであること」を検証する。
func require(o *Order, now time.Time, op string, allowed ...string) error {
	if s := o.GetStatus(now); !slices.Contains(allowed, s) {
		return fmt.Errorf("%w: order %d: cannot %s when %s", ErrInvalidOperation, o.ID, op, s)
	}
	return nil
}

// Pay は支払い処理。期限切れ（バッチ有無に関係なく）なら GetStatus が expired を返すので拒否される。
func Pay(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := require(o, now, "pay", StatusPendingPayment); err != nil {
			return err
		}
		o.PaidAt = &now
		return nil
	})
}

// Ship は発送処理。
func Ship(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := require(o, now, "ship", StatusPaid); err != nil {
			return err
		}
		o.ShippedAt = &now
		return nil
	})
}

// Deliver は配達完了処理。
func Deliver(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := require(o, now, "deliver", StatusShipped); err != nil {
			return err
		}
		o.DeliveredAt = &now
		return nil
	})
}

// Cancel はキャンセル処理。
func Cancel(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := require(o, now, "cancel", StatusPendingPayment, StatusPaid); err != nil {
			return err
		}
		o.CanceledAt = &now
		return nil
	})
}

// ListExpired は期限切れ注文の一覧（読み取り専用）。
// 通知メール送信や在庫引当解除など「副作用」が必要な場合のバッチはこれを使う。
// ステータスを書き換えないので、支払いと競合して支払い事実を消すことはない。
func ListExpired(repo *Repository, now time.Time) []Order {
	var out []Order
	for _, o := range repo.All() {
		if o.GetStatus(now) == StatusExpired {
			out = append(out, o)
		}
	}
	return out
}
