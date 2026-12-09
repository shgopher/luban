// Package order 模拟一个"库"：它只负责在关键路径上打点，
// 完全不知道数据最后被送去哪个后端，也不关心采样率是多少。
package order

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Charge 记一个 charge span。这里从全局 Provider 取 Tracer：
// 应用没装 SDK 时拿到的是 no-op 实现，装了以后同一行代码自动开始产出数据。
func Charge(ctx context.Context, orderID string) error {
	tracer := otel.Tracer("order")
	ctx, span := tracer.Start(ctx, "charge")
	defer span.End()

	span.SetAttributes(attribute.String("order.id", orderID))

	_ = ctx // 真实库里 ctx 会继续往下传给下游调用
	return nil
}
