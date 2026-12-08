package read_derived

import (
	"errors"
	"sync"
)

var ErrNotFound = errors.New("order not found")

// Repository は DB の代わりのインメモリリポジトリ（[]Order）。
// write_status.Repository と同じ API（Status での検索だけが無い）。
type Repository struct {
	mu     sync.Mutex
	orders []Order
}

func NewRepository(orders ...Order) *Repository {
	return &Repository{orders: append([]Order(nil), orders...)}
}

// Get は注文のコピーを返す。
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

// Save は行全体を上書きする（後勝ち）。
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

// Update は最新の行に対して fn をアトミックに適用する。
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

// All は全件のコピーを返す。
func (r *Repository) All() []Order {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Order(nil), r.orders...)
}
