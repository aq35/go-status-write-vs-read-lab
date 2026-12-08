package read_derived

import "time"

// ---------------------------------------------------------------------------
// 素朴な実装（v1）: エッジケースを考慮する前の実装。
// 各処理は「事実（日時）を記録する」だけ。Status は書かない。
// ---------------------------------------------------------------------------

// NaivePay は支払い処理。
func NaivePay(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.PaidAt = &now
	return repo.Save(o)
}

// NaiveShip は発送処理。
func NaiveShip(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.ShippedAt = &now
	return repo.Save(o)
}

// NaiveDeliver は配達完了処理。
func NaiveDeliver(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.DeliveredAt = &now
	return repo.Save(o)
}

// NaiveCancel はキャンセル処理。
func NaiveCancel(repo *Repository, id int, now time.Time) error {
	o, err := repo.Get(id)
	if err != nil {
		return err
	}
	o.CanceledAt = &now
	return repo.Save(o)
}

// 支払期限切れバッチは「存在しない」。
// 期限切れは GetStatus(now) が now と PaymentDeadline から導出するため、
// ステータスを書き換えるバッチが不要になる。
