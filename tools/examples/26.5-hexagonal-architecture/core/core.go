// Package core 是六边形的应用核心：只依赖端口，不认识 HTTP、CLI、MySQL、Kafka。
package core

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Order struct {
	ID      string
	Status  string // CREATED / PAID / SHIPPED / CANCELLED
	Version int
}

var (
	ErrNotFound    = errors.New("订单不存在")
	ErrShipped     = errors.New("已发货，不能取消")
	ErrEmptyReason = errors.New("取消原因不能为空")
)

// OrderRepo 是端口：由核心定义，形状按核心需要来长。
type OrderRepo interface {
	Find(ctx context.Context, id string) (*Order, error)
	Save(ctx context.Context, o *Order) error
}

// EventBus 是第二个端口：核心只说"我要能发事件"，不说是 Kafka 还是日志。
type EventBus interface {
	Publish(ctx context.Context, topic string, payload map[string]any) error
}

// Clock 让时间也可替换，测试里钉死成固定值。
type Clock interface{ Now() time.Time }

type CancelOrder struct {
	repo OrderRepo
	bus  EventBus
	clk  Clock
}

func NewCancelOrder(repo OrderRepo, bus EventBus, clk Clock) *CancelOrder {
	return &CancelOrder{repo: repo, bus: bus, clk: clk}
}

// Handle 是唯一的业务规则入口：两个入口、两个出口都经过它。
func (s *CancelOrder) Handle(ctx context.Context, id, reason string) (*Order, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, ErrEmptyReason
	}
	o, err := s.repo.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if o.Status == "CANCELLED" {
		return o, nil // 幂等：重复取消直接返回当前状态
	}
	if o.Status == "SHIPPED" {
		return nil, ErrShipped
	}
	o.Status = "CANCELLED"
	o.Version++
	if err := s.repo.Save(ctx, o); err != nil {
		return nil, err
	}
	// 事件发布失败不回滚业务：真实项目用 outbox 保证最终送达。
	_ = s.bus.Publish(ctx, "order.cancelled", map[string]any{
		"order_id": o.ID,
		"reason":   reason,
		"at":       s.clk.Now().UTC().Format(time.RFC3339),
	})
	return o, nil
}
