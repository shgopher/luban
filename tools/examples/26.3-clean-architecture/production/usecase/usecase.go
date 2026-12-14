// ② 应用业务规则：和原理版逐字相同，只认识 entity 和自己定义的端口。
package usecase

import (
	"context"
	"time"

	"clean263/production/entity"
)

// OrderRepo 是②层提出的端口（port）：给我 id 还我订单，把订单存回去。
// 签名里没有 gorm、没有 SQL、没有 DSN——②层不知道数据存在 MySQL 还是文件。
type OrderRepo interface {
	Find(ctx context.Context, id string) (*entity.Order, error)
	Save(ctx context.Context, o *entity.Order) error
}

// Notifier 是第二个端口：支付成功后通知外部系统（这里会对真实 HTTP 网关发请求）。
type Notifier interface {
	Paid(ctx context.Context, orderID string) error
}

type Clock interface{ Now() time.Time }

type PayCommand struct{ OrderID string }

type PayResult struct {
	OrderID string
	Status  string
	PaidAt  time.Time
}

type PayOrder struct {
	repo     OrderRepo
	notifier Notifier
	clock    Clock
}

func NewPayOrder(repo OrderRepo, notifier Notifier, clock Clock) *PayOrder {
	return &PayOrder{repo: repo, notifier: notifier, clock: clock}
}

// Handle 编排：找订单 → 跑业务规则 → 存回 → 通知。
// 通知失败不回滚支付：这是业务策略，写在用例里，不藏在 Notifier 实现里。
func (uc *PayOrder) Handle(ctx context.Context, cmd PayCommand) (PayResult, error) {
	o, err := uc.repo.Find(ctx, cmd.OrderID)
	if err != nil {
		return PayResult{}, err
	}
	if err := o.Pay(); err != nil {
		return PayResult{}, err
	}
	if err := uc.repo.Save(ctx, o); err != nil {
		return PayResult{}, err
	}
	res := PayResult{OrderID: o.ID, Status: o.Status, PaidAt: uc.clock.Now()}
	if err := uc.notifier.Paid(ctx, o.ID); err != nil {
		return res, err // 支付已落库，通知失败单独返回
	}
	return res, nil
}
