package http

import (
	"context"

	"example.com/shop/internal/adapter/mysql"
	"example.com/shop/internal/domain"
)

// Handle 故意直接 import 另一个 adapter：这是第二条越界依赖。
func Handle(o domain.Order) error {
	var r mysql.Repo
	return r.Save(context.Background(), o.ID)
}
