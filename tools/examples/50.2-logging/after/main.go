// after：同一组请求，改成结构化日志 + trace_id，并把 trace 传播进 context。
// 关键只有一处：trace_id 在入口生成，之后所有服务从 context 里取，不需要业务函数手写。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"
)

type ctxKey struct{}

type span struct {
	traceID string
	spanID  string
}

// traceHandler 是文章里的“一个注入点”：所有日志自动带上 context 里的 trace_id/span_id。
type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc, ok := ctx.Value(ctxKey{}).(span); ok {
		r.AddAttrs(slog.String("trace_id", sc.traceID), slog.String("span_id", sc.spanID))
	}
	return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(as)}
}

func (h traceHandler) WithGroup(n string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(n)}
}

type req struct {
	id      int
	orderID string
	fail    bool
}

func main() {
	base := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	// service / env 这类固定字段在启动时绑定一次，而不是每条日志手写
	log := slog.New(traceHandler{base}).With(
		slog.String("service.name", "order"),
		slog.String("deployment.environment.name", "prod"),
	)

	n := flag.Int("n", 4, "请求数；每 10 个里第 1 个失败")
	flag.Parse()

	for i := 1; i <= *n; i++ {
		r := req{id: i, orderID: fmt.Sprintf("o_%04d", 8811+i), fail: i%10 == 1}
		// 入口只生成一次 trace_id，后面逐层传 ctx
		ctx := context.WithValue(context.Background(), ctxKey{}, span{
			traceID: traceID(r.id),
			spanID:  spanID(r.id, "gateway"),
		})
		// 每跳一个 span：父 span 的 ID 不变，span_id 各跳不同
		gwCtx := withSpan(ctx, r.id, "gateway")
		gateway(gwCtx, log, r)

		orderCtx := withSpan(ctx, r.id, "order")
		order(orderCtx, log, r)

		stockCtx := withSpan(ctx, r.id, "stock")
		stock(stockCtx, log, r)
	}
}

func withSpan(ctx context.Context, n int, who string) context.Context {
	return context.WithValue(ctx, ctxKey{}, span{
		traceID: traceID(n),
		spanID:  spanID(n, who),
	})
}

// 固定 ID，方便读者对照本文输出；线上由 W3C traceparent 或 SDK 生成。
// W3C 规定 trace_id 16 字节（32 个十六进制字符）、span_id 8 字节（16 个字符）。
func traceID(n int) string { return "4bf92f3577b34da6a3ce929d0" + hex(uint64(n), 8) }

func spanID(n int, who string) string {
	base := map[string]uint64{"gateway": 0x00f067aa, "order": 0x10f067aa, "stock": 0x20f067aa}
	return hex(base[who], 8) + hex(uint64(n), 8)
}

func hex(v uint64, width int) string {
	const digits = "0123456789abcdef"
	b := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		b[i] = digits[v&0xf]
		v >>= 4
	}
	return string(b)
}

func gateway(ctx context.Context, log *slog.Logger, r req) {
	start := time.Now()
	log.InfoContext(ctx, "request started",
		slog.String("http.request.method", "POST"),
		slog.String("route", "/orders/{id}"), // 模板，不是 /orders/o_8812
	)
	log.DebugContext(ctx, "route matched", slog.Duration("took", time.Since(start)))
}

func order(ctx context.Context, log *slog.Logger, r req) {
	start := time.Now()
	if r.fail {
		log.ErrorContext(ctx, "order create failed",
			slog.String("order_id", r.orderID),
			slog.String("error.type", "*url.Error"),
			slog.String("error.code", "STOCK_TIMEOUT"),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return
	}
	log.InfoContext(ctx, "order created",
		slog.String("order_id", r.orderID),
		slog.String("channel", "app"),
		slog.Int("amount_cents", 12900),
	)
}

func stock(ctx context.Context, log *slog.Logger, r req) {
	if r.fail {
		log.WarnContext(ctx, "stock check degraded",
			slog.String("sku_id", "6601"),
			slog.String("reason", "upstream_timeout"), // 系统自己恢复/降级 → WARN
		)
		return
	}
	log.InfoContext(ctx, "stock checked", slog.String("sku_id", "6601"))
}
