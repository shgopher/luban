// 采样实验：造 1000 条 trace，其中 10 条错误、90 条慢请求、900 条正常。
// 全部以 100% 比例发给 Collector，由 Collector 的 head / tail 配置决定留多少。
// 这样“采样决策发生在哪一层”变成两套配置、同一批流量、可数的 span。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	n := flag.Int("n", 1000, "trace 条数")
	otlp := flag.String("otlp", "http://127.0.0.1:4318/v1/traces", "OTLP/HTTP 端点")
	flag.Parse()

	ctx := context.Background()
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(*otlp), otlptracehttp.WithInsecure())
	if err != nil {
		log.Fatal(err)
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithSampler(sdktrace.AlwaysSample()), // 应用侧全采，采样交给 Collector
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "checkout"))),
	)
	defer tp.Shutdown(ctx)
	tr := tp.Tracer("checkout")

	// 分层：前 1% 错误，接下来 9% 慢请求，其余正常。
	errorN, slowN := *n/100, *n/10
	if errorN == 0 {
		errorN = 1
	}
	var errCount, slowCount int
	start := time.Now().Add(-time.Hour) // 时间戳放在过去，免得一条条 sleep
	for i := 0; i < *n; i++ {
		dur := 20 * time.Millisecond
		failed := false
		switch {
		case i < errorN:
			dur, failed, errCount = 40*time.Millisecond, true, errCount+1
		case i < errorN+slowN:
			dur, slowCount = 600*time.Millisecond, slowCount+1
		}

		ts := start.Add(time.Duration(i) * time.Second)
		rootCtx, root := tr.Start(ctx,
			"POST /checkout",
			trace.WithTimestamp(ts),
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("http.request.method", "POST"), attribute.String("http.route", "/checkout")),
		)
		if failed {
			root.SetStatus(codes.Error, "payment declined")
		}

		// 两个子 span，凑出“父 total = self + 子”的形状
		_, db := tr.Start(rootCtx, "SELECT orders", trace.WithTimestamp(ts.Add(2*time.Millisecond)),
			trace.WithAttributes(attribute.String("db.system", "mysql")))
		db.End(trace.WithTimestamp(ts.Add(12 * time.Millisecond)))
		_, cart := tr.Start(rootCtx, "GET cart", trace.WithTimestamp(ts.Add(14*time.Millisecond)))
		cart.End(trace.WithTimestamp(ts.Add(18 * time.Millisecond)))

		root.End(trace.WithTimestamp(ts.Add(dur)))
	}

	fmt.Printf("已发送 %d 条 trace（每条 3 个 span，共 %d 个 span）\n", *n, *n*3)
	fmt.Printf("其中错误 trace %d 条、慢 trace（>=600ms）%d 条、正常 %d 条\n", errCount, slowCount, *n-errCount-slowCount)
}
