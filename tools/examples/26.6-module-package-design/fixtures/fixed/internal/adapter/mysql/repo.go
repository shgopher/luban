package mysql

import (
	"context"

	"example.com/shop/internal/domain"
)

// Repo 是存储接口的一个真实实现（夹具里不连库）。
type Repo struct{}

func (Repo) Save(ctx context.Context, id string) error {
	_ = domain.Order{ID: id}
	return nil
}
