package write_status

import (
	"errors"
	"sync"
)

var ErrNotFound = errors.New("order not found")

// Repository は DB の代わりのインメモリリポジトリ（[]Order）。
type Repository struct {
	mu     sync.Mutex
	orders []Order
}

func NewRepository(orders ...Order) *Repository {
	return &Repository{orders: append([]Order(nil), orders...)}
}

// Get は注文のコピーを返す（DB から SELECT した行に相当）。
func (r *Repository) Get(id int) (Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, o := range r.orders {
		if o.ID == id {
			return o, nil
		}
	}
	return Order{}, ErrNotFound
}

// Save は行全体を上書きする（ORM の save() / UPDATE 全カラム に相当）。
// 読んだ時点から他の処理が更新していても、後勝ちで上書きする。
func (r *Repository) Save(o Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.orders {
		if r.orders[i].ID == o.ID {
			r.orders[i] = o
			return nil
		}
	}
	return ErrNotFound
}

// Update は最新の行に対して fn をアトミックに適用する
// （SELECT ... FOR UPDATE + UPDATE、あるいは楽観ロックに相当）。
// fn がエラーを返した場合は何も書き込まない。
func (r *Repository) Update(id int, fn func(o *Order) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.orders {
		if r.orders[i].ID == id {
			o := r.orders[i]
			if err := fn(&o); err != nil {
				return err
			}
			r.orders[i] = o
			return nil
		}
	}
	return ErrNotFound
}

// FindByStatus は Status カラムで絞り込む（WHERE status = ? に相当）。
func (r *Repository) FindByStatus(status string) []Order {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Order
	for _, o := range r.orders {
		if o.Status == status {
			out = append(out, o)
		}
	}
	return out
}
