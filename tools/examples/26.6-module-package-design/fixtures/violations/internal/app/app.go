package app

import (
	"context"

	"example.com/shop/internal/domain"
	"example.com/shop/internal/ports"
	"example.com/shop/internal/util"
)

// Run 编排一个用例，允许依赖 domain / ports / util。
func Run(r ports.Repo, o domain.Order) error {
	_ = util.Format(o.ID)
	return r.Save(context.Background(), o.ID)
}
