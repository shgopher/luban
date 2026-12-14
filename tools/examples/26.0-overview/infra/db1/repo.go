package db1

import (
	"context"
	"fmt"

	"luban260/domain"
	"luban260/usecase"
)

// Repo 是存储实现之一。这里用内存 map 代替真实数据库，
// 只为把「换实现要改几个文件」这件事跑出来；生产实现见 26.2/26.3。
type Repo struct{ rows map[string]domain.Order }

func New() *Repo { return &Repo{rows: make(map[string]domain.Order)} }

func (r *Repo) Save(_ context.Context, o domain.Order) error {
	r.rows[o.ID] = o
	fmt.Printf("存到 db1：%s 应付 %d 分\n", o.ID, o.Payable)
	return nil
}

var _ usecase.Repo = (*Repo)(nil)
