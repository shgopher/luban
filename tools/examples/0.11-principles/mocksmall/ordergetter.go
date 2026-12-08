package mocksmall

import "context"

type Order struct{ ID string }

// OrderGetter 是消费方声明的小接口：只要一个方法。
type OrderGetter interface {
	Get(ctx context.Context, id string) (*Order, error)
}
