package db2

import (
	"context"
	"fmt"

	"luban260/domain"
	"luban260/usecase"
)

// Repo 是另一个存储实现，签名与 db1 完全一样，业务侧无需认识它。
type Repo struct{ rows map[string]domain.Order }

func New() *Repo { return &Repo{rows: make(map[string]domain.Order)} }

func (r *Repo) Save(_ context.Context, o domain.Order) error {
	r.rows[o.ID] = o
	fmt.Printf("存到 db2：%s 应付 %d 分\n", o.ID, o.Payable)
	return nil
}

var _ usecase.Repo = (*Repo)(nil)
