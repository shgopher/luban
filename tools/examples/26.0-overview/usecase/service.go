package usecase

import (
	"context"

	"luban260/domain"
)

// Repo 是业务侧写下的需求：能存一笔订单就够了。
// 接口定义在业务侧，实现放在外面，依赖箭头因此由外向内。
type Repo interface {
	Save(context.Context, domain.Order) error
}

type Service struct{ Repo Repo }

// Place 先算规则，再交给注入进来的实现去存。
func (s Service) Place(ctx context.Context, o domain.Order) (domain.Order, error) {
	o = domain.Price(o)
	return o, s.Repo.Save(ctx, o)
}
