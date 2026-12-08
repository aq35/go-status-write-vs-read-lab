// Package read_derived は「Read 時に事実と現在時刻からステータスを導出する」設計（状態導出型）。
//
// Order は Status フィールドを持たず、PaidAt などの日時の事実だけを保持する。
// ステータスは GetStatus(now) が毎回計算する。書き込み側は「事実を記録する」だけ。
package read_derived

import "time"

const (
	StatusPendingPayment = "pending_payment" // 支払い待ち
	StatusPaid           = "paid"            // 支払い済み
	StatusShipped        = "shipped"         // 発送済み
	StatusDelivered      = "delivered"       // 配達完了
	StatusCanceled       = "canceled"        // キャンセル
	StatusExpired        = "expired"         // 支払期限切れ
)

// Order は注文。Status フィールドは持たない。
type Order struct {
	ID              int
	PaymentDeadline time.Time // 支払期限

	PaidAt      *time.Time
	ShippedAt   *time.Time
	DeliveredAt *time.Time
	CanceledAt  *time.Time
}

// NewOrder は注文を作る（事実がまだ何もない＝支払い待ち）。
func NewOrder(id int, deadline time.Time) Order {
	return Order{ID: id, PaymentDeadline: deadline}
}

// happened は「その事実が now 時点までに起きているか」。
// now より未来の日時は無視するので、過去時点のステータスも再現できる。
func happened(t *time.Time, now time.Time) bool {
	return t != nil && !t.After(now)
}

// GetStatus は事実と現在時刻からステータスを計算する。
// ステータスの決定ロジックはこの 1 箇所だけに存在する。
// 上から順に優先度が高い（キャンセルが最優先）。
func (o Order) GetStatus(now time.Time) string {
	switch {
	case happened(o.CanceledAt, now):
		return StatusCanceled
	case happened(o.DeliveredAt, now):
		return StatusDelivered
	case happened(o.ShippedAt, now):
		return StatusShipped
	case happened(o.PaidAt, now):
		return StatusPaid
	case !now.Before(o.PaymentDeadline):
		return StatusExpired
	default:
		return StatusPendingPayment
	}
}

// Anomalies はビジネスルール上ありえない事実の組み合わせを列挙する。
// 事実が上書きされずに残るので、不整合が「後から検出できる」。
func (o Order) Anomalies() []string {
	var out []string
	if o.PaidAt != nil && !o.PaidAt.Before(o.PaymentDeadline) {
		out = append(out, "支払期限後に支払いが記録されている")
	}
	if o.ShippedAt != nil && o.PaidAt == nil {
		out = append(out, "未払いなのに発送が記録されている")
	}
	if o.DeliveredAt != nil && o.ShippedAt == nil {
		out = append(out, "未発送なのに配達完了が記録されている")
	}
	if o.CanceledAt != nil && o.ShippedAt != nil {
		out = append(out, "キャンセルと発送が両方記録されている")
	}
	return out
}
