package doubles

import "errors"

var ErrAlreadyPaid = errors.New("already paid")

type Order struct {
	ID     string
	Status string
	Total  int
}

//go:generate mockgen -source=types.go -destination=mock_store_test.go -package=doubles

type Store interface {
	Get(id string) (Order, error)
	Save(o Order) error
}

type Notifier interface {
	Notify(userID, msg string) error
}

type Service struct {
	store    Store
	notifier Notifier
}

func NewService(s Store, n Notifier) *Service { return &Service{store: s, notifier: n} }
