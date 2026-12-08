// Package write_status は「いろんな処理がステータス1カラムを直接書き換える」設計（状態保存型）。
//
// Order は Status を持ち、支払い・発送・配達・キャンセル・期限切れバッチなど
// 書き込み側の各処理が order.Status = "..." を直接更新する。
// 現実のシステムによくある形に合わせ、日時の事実（PaidAt など）も併せて保持する。
// つまり「Status」と「日時の事実」という 2 つの真実の源（source of truth）を持つ。
package write_status

import "time"

const (
	StatusPendingPayment = "pending_payment" // 支払い待ち
	StatusPaid           = "paid"            // 支払い済み
	StatusShipped        = "shipped"         // 発送済み
	StatusDelivered      = "delivered"       // 配達完了
	StatusCanceled       = "canceled"        // キャンセル
	StatusExpired        = "expired"         // 支払期限切れ
)

// Order は注文。Status は書き込み側の各処理が責任を持って更新する。
type Order struct {
	ID              int
	Status          string
	PaymentDeadline time.Time // 支払期限

	PaidAt      *time.Time
	ShippedAt   *time.Time
	DeliveredAt *time.Time
	CanceledAt  *time.Time
}

// NewOrder は支払い待ちの注文を作る。
func NewOrder(id int, deadline time.Time) Order {
	return Order{ID: id, Status: StatusPendingPayment, PaymentDeadline: deadline}
}
