// 应用侧：这里是唯一知道"数据去哪"的地方。
// 业务库（library/charge.go）一行都不改，换后端只改这个文件里的几行装配。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"

	order "luban/example/509otel/library"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run() error {
	backend := flag.String("sdk", "off", "off=不装 SDK；mem=装 SDK 导到内存；otlp=装 SDK 经 OTLP 导到 Collector")
	endpoint := flag.String("endpoint", "127.0.0.1:4318", "OTLP/HTTP 目标地址")
	n := flag.Int("n", 3, "调用 Charge 的次数")
	flag.Parse()

	ctx := context.Background()
	// SDK 内部出的错（后端连不上、鉴权失败）走这里，而不是 panic 或返回给业务。
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		fmt.Printf("观测导出失败（业务不受影响）：%v\n", err)
	}))

	var (
		mem      *tracetest.InMemoryExporter
		shutdown func(context.Context) error
	)

	switch *backend {
	case "off":
		shutdown = func(context.Context) error { return nil }
		// 直接问一句：这个 span 记不记录？no-op 实现会回答 false。
		_, probe := otel.Tracer("probe").Start(ctx, "probe")
		fmt.Printf("SDK：未安装 —— 探针 span 的 IsRecording()=%v，tracer 是 no-op\n", probe.IsRecording())
		probe.End()

	case "mem":
		mem = tracetest.NewInMemoryExporter()
		tp := newProvider(mem, false) // 同步导出：跑完立即可见；生产用批量，见下
		otel.SetTracerProvider(tp)    // 全局注册一次，库里的 otel.Tracer 立刻生效
		shutdown = tp.Shutdown
		fmt.Println("SDK：已安装 —— 导出器 = 内存（代表任意一个后端）")

	case "otlp":
		exp, err := otlptracehttp.New(ctx,
			otlptracehttp.WithEndpoint(*endpoint),
			otlptracehttp.WithInsecure(),
			otlptracehttp.WithTimeout(2*time.Second),
			otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
		)
		if err != nil {
			return err
		}
		tp := newProvider(exp, true) // 批量导出：生产默认，减少网络往返
		otel.SetTracerProvider(tp)
		shutdown = tp.Shutdown
		fmt.Printf("SDK：已安装 —— 导出器 = OTLP/HTTP → %s\n", *endpoint)

	default:
		return fmt.Errorf("未知 -sdk=%s", *backend)
	}

	// 业务代码：三个 -sdk 取值下完全一样，一个字都没变。
	for i := 1; i <= *n; i++ {
		if err := order.Charge(ctx, fmt.Sprintf("A-100%d", i)); err != nil {
			return err
		}
	}
	fmt.Printf("业务调用 %d 次，全部返回 nil —— 观测出问题不阻塞业务\n", *n)

	if mem != nil {
		spans := mem.GetSpans()
		fmt.Printf("导出器收到 span：%d 条\n", len(spans))
		for _, s := range spans {
			fmt.Printf("  name=%-7s order.id=%-7s service.name=%s\n",
				s.Name, attr(s.Attributes, "order.id"), attr(s.Resource.Attributes(), "service.name"))
		}
	}

	flushCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := shutdown(flushCtx); err != nil {
		fmt.Printf("关闭导出器失败：%v\n", err)
	}
	return nil
}

// newProvider 里的每一个决定——采样率、资源属性、批量、往哪导——
// 都属于应用，不属于库。换后端时只动这里，不动 library/。
func newProvider(exp sdktrace.SpanExporter, batch bool) *sdktrace.TracerProvider {
	res, _ := resource.Merge(resource.Default(), resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName("order"),
		semconv.ServiceVersion("1.4.2"),
		attribute.String("deployment.environment.name", "prod"),
	))
	opts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(1.0))),
	}
	if batch {
		opts = append(opts, sdktrace.WithBatcher(exp))
	} else {
		opts = append(opts, sdktrace.WithSyncer(exp))
	}
	return sdktrace.NewTracerProvider(opts...)
}

func attr(attrs []attribute.KeyValue, key string) string {
	for _, kv := range attrs {
		if string(kv.Key) == key {
			return kv.Value.Emit()
		}
	}
	return "-"
}
