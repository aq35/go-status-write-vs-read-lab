package write_status

import "time"

// ---------------------------------------------------------------------------
// 素朴な実装（v1）: エッジケースを考慮する前の「よくある最初の実装」。
// 各処理が Get → 変更 → Save し、order.Status を直接書き換える。
// ---------------------------------------------------------------------------

// NaivePay は支払い処理。
func NaivePay(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.PaidAt = &now
	o.Status = StatusPaid
	return repo.Save(o)
}

// NaiveShip は発送処理。
func NaiveShip(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.ShippedAt = &now
	o.Status = StatusShipped
	return repo.Save(o)
}

// NaiveDeliver は配達完了処理。
func NaiveDeliver(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.DeliveredAt = &now
	o.Status = StatusDelivered
	return repo.Save(o)
}

// NaiveCancel はキャンセル処理。
func NaiveCancel(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.CanceledAt = &now
	o.Status = StatusCanceled
	return repo.Save(o)
}

// FindExpireTargets は期限切れバッチの対象抽出フェーズ。
// 「Status が支払い待ち かつ 期限を過ぎている」注文のスナップショットを返す。
func FindExpireTargets(repo *Repository, now time.Time) []Order {
	var targets []Order
	for _, o := range repo.FindByStatus(StatusPendingPayment) {
		if !now.Before(o.PaymentDeadline) {
			targets = append(targets, o)
		}
	}
	return targets
}

// NaiveApplyExpire は期限切れバッチの書き込みフェーズ。
// 抽出時のスナップショットをそのまま Status=expired にして Save する。
func NaiveApplyExpire(repo *Repository, targets []Order) {
	for _, o := range targets {
		o.Status = StatusExpired
		_ = repo.Save(o)
	}
}

// NaiveExpireUnpaidBatch は支払期限切れバッチ（抽出 → 書き込み）。
// 実運用では対象が数万件あり、抽出から書き込みまでに時間差が生まれる。
func NaiveExpireUnpaidBatch(repo *Repository, now time.Time) {
	NaiveApplyExpire(repo, FindExpireTargets(repo, now))
}
