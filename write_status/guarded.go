package write_status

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
//   1. 遷移表（どの Status からどの Status へ行けるか）を定義し、全書き込み箇所で使う
//   2. 古いスナップショットで上書きしないよう、最新行に対して Update する
//   3. バッチは書き込み直前に「まだ対象か」を再チェックする
//   4. 支払い処理にも「期限切れ判定」を重複して書く（バッチ未実行の時間帯対策）
//
// それでも「期限を過ぎたがバッチ未実行」の間は Status が pending_payment のまま
// 読まれてしまう問題は、書き込み側だけでは解決できない。
// ---------------------------------------------------------------------------

var (
	ErrInvalidTransition       = errors.New("invalid status transition")
	ErrPaymentDeadlineExceeded = errors.New("payment deadline exceeded")
)

// transitions は許可される状態遷移。新しい Status や処理を足すたびに更新が必要。
var transitions = map[string][]string{
	StatusPendingPayment: {StatusPaid, StatusCanceled, StatusExpired},
	StatusPaid:           {StatusShipped, StatusCanceled},
	StatusShipped:        {StatusDelivered},
	// delivered / canceled / expired は終端状態
}

func transition(o *Order, to string) error {
	if !slices.Contains(transitions[o.Status], to) {
		return fmt.Errorf("%w: order %d: %s -> %s", ErrInvalidTransition, o.ID, o.Status, to)
	}
	o.Status = to
	return nil
}

// Pay は支払い処理。
func Pay(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		// エッジケース: 期限は過ぎたがバッチがまだ走っていない。
		// Status だけ見ると pending_payment なので、期限判定をここにも重複して書く必要がある。
		if o.Status == StatusPendingPayment && !now.Before(o.PaymentDeadline) {
			return fmt.Errorf("%w: order %d", ErrPaymentDeadlineExceeded, o.ID)
		}
		if err := transition(o, StatusPaid); err != nil {
			return err
		}
		o.PaidAt = &now
		return nil
	})
}

// Ship は発送処理。
func Ship(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := transition(o, StatusShipped); err != nil {
			return err
		}
		o.ShippedAt = &now
		return nil
	})
}

// Deliver は配達完了処理。
func Deliver(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := transition(o, StatusDelivered); err != nil {
			return err
		}
		o.DeliveredAt = &now
		return nil
	})
}

// Cancel はキャンセル処理。
func Cancel(repo *Repository, id int, now time.Time) error {
	return repo.Update(id, func(o *Order) error {
		if err := transition(o, StatusCanceled); err != nil {
			return err
		}
		o.CanceledAt = &now
		return nil
	})
}

// ApplyExpire は期限切れバッチの書き込みフェーズ（ガード付き）。
// 抽出時のスナップショットは信用せず、最新行で条件を再チェックしてから書き込む。
// 戻り値は実際に expired にした件数。
func ApplyExpire(repo *Repository, targets []Order, now time.Time) int {
	n := 0
	for _, t := range targets {
		err := repo.Update(t.ID, func(o *Order) error {
			// 抽出後に支払われた / キャンセルされたものはスキップ
			if o.PaidAt != nil || now.Before(o.PaymentDeadline) {
				return ErrInvalidTransition
			}
			return transition(o, StatusExpired)
		})
		if err == nil {
			n++
		}
	}
	return n
}

// ExpireUnpaidBatch は支払期限切れバッチ（ガード付き）。
func ExpireUnpaidBatch(repo *Repository, now time.Time) int {
	return ApplyExpire(repo, FindExpireTargets(repo, now), now)
}
