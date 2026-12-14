package service

import (
	"context"

	"luban260/domain"
	"luban260/infra/db1" // 业务侧直接认识具体实现：换实现就要改这个文件
)

type Service struct{ Repo *db1.Repo }

func (s Service) Place(ctx context.Context, o domain.Order) (domain.Order, error) {
	o = domain.Price(o)
	return o, s.Repo.Save(ctx, o)
}
