package mockbig

import "context"

// OrderRepo 是实现方定义的大接口：10 个方法。
//
// 消费方只用到 Get，其余 9 个方法在 fake 里都是噪音。
type OrderRepo interface {
	Get(ctx context.Context, id string) (*Order, error)
	List(ctx context.Context, userID string) ([]*Order, error)
	Create(ctx context.Context, o *Order) error
	Update(ctx context.Context, o *Order) error
	Delete(ctx context.Context, id string) error
	Archive(ctx context.Context, id string) error
	Restore(ctx context.Context, id string) error
	Count(ctx context.Context, userID string) (int, error)
	BatchGet(ctx context.Context, ids []string) ([]*Order, error)
	Export(ctx context.Context, userID string) ([]byte, error)
	Purge(ctx context.Context, id string) error
}
