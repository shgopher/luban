package http

import (
	"context"

	"example.com/shop/internal/domain"
	"example.com/shop/internal/ports"
)

// Handle 只依赖核心与端口，不再直接依赖另一个 adapter。
func Handle(o domain.Order, r ports.Repo) error {
	return r.Save(context.Background(), o.ID)
}
