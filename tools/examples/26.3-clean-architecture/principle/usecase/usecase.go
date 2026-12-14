// ② 应用业务规则：编排一次支付。只认识内圈的 entity 和自己定义的端口。
package usecase

import (
	"context"
	"time"

	"clean262/principle/entity"
)

// OrderRepo 是②层提出的「需求」：给我 id，还我订单；把订单存回去。
// 签名里没有 *gorm.DB、没有文件路径、没有 SQL——②层不关心数据存在哪。
type OrderRepo interface {
	Find(ctx context.Context, id string) (*entity.Order, error)
	Save(ctx context.Context, o *entity.Order) error
}

// Clock 把「现在几点」也变成可替换的依赖，边界时间才能固定下来复跑。
type Clock interface{ Now() time.Time }

type PayCommand struct{ OrderID string }

// PayResult 是②层的出参，不是 entity 本身——实体不穿过边界。
type PayResult struct {
	OrderID string
	Status  string
	PaidAt  time.Time
}

type PayOrder struct {
	repo  OrderRepo
	clock Clock
}

func NewPayOrder(repo OrderRepo, clock Clock) *PayOrder {
	return &PayOrder{repo: repo, clock: clock}
}

// Handle 是一次用例的完整编排：找 → 算 → 存 → 出参。业务规则委托给 entity.Pay。
func (uc *PayOrder) Handle(ctx context.Context, cmd PayCommand) (PayResult, error) {
	o, err := uc.repo.Find(ctx, cmd.OrderID)
	if err != nil {
		return PayResult{}, err
	}
	if err := o.Pay(); err != nil { // 规则在 entity 里
		return PayResult{}, err
	}
	if err := uc.repo.Save(ctx, o); err != nil {
		return PayResult{}, err
	}
	return PayResult{OrderID: o.ID, Status: o.Status, PaidAt: uc.clock.Now()}, nil
}
