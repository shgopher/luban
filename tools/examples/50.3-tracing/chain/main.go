// 生产层演示：三个服务（gateway → order → inventory）用 OTel SDK + otelhttp 自动埋点，
// span 通过 OTLP/HTTP 发给 Collector，由 Collector 落地文件；链路是否完整由文件里的
// trace_id/parent_span_id 说话，不在应用里打印。
//
// 跑法见 README：先起 Collector，再 go run ./chain -n 50。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func newProvider(ctx context.Context, service string, ratio float64, endpoint string) *sdktrace.TracerProvider {
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint), otlptracehttp.WithInsecure())
	if err != nil {
		log.Fatalf("创建 OTLP exporter 失败: %v", err)
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		// ParentBased：有上游就听上游的采样决定，没有才用本地比例。
		// 只写 TraceIDRatioBased 会让下游推翻上游决定，出现“半棵树”。
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
	)
}

// spanName 把 span 名做成模板，避免 /orders/8812 这种变量把基数打爆。
func spanName(op string) otelhttp.Option {
	return otelhttp.WithSpanNameFormatter(func(_ string, _ *http.Request) string { return op })
}

func main() {
	n := flag.Int("n", 50, "发送的请求数")
	ratio := flag.Float64("ratio", 1.0, "SDK 头采样比例，1.0 = 全采")
	errPct := flag.Int("err", 0, "库存失败请求的百分比")
	breakMode := flag.String("break", "", "goroutine：模拟异步段用 context.Background() 丢上下文")
	otlp := flag.String("otlp", "http://127.0.0.1:4318/v1/traces", "OTLP/HTTP 端点")
	flag.Parse()

	ctx := context.Background()
	// 关键一行：不设置 propagator，SDK 默认是 no-op，traceparent 根本不会写进 header。
	otel.SetTextMapPropagator(propagation.TraceContext{})

	tpGW := newProvider(ctx, "gateway", *ratio, *otlp)
	tpOrder := newProvider(ctx, "order", *ratio, *otlp)
	tpInv := newProvider(ctx, "inventory", *ratio, *otlp)
	defer func() {
		shutdown := context.Background()
		for _, tp := range []*sdktrace.TracerProvider{tpGW, tpOrder, tpInv} {
			if err := tp.Shutdown(shutdown); err != nil {
				log.Printf("flush 失败: %v", err)
			}
		}
	}()

	// inventory：叶子服务，按比例返回 500
	invMux := http.NewServeMux()
	invMux.HandleFunc("/stock", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Millisecond)
		if rand.Intn(100) < *errPct {
			http.Error(w, "stock service unavailable", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `{"ok":true}`)
	})
	inv := httptest.NewServer(otelhttp.NewHandler(invMux, "inventory", otelhttp.WithTracerProvider(tpInv), spanName("GET /stock")))
	defer inv.Close()

	// order：调 inventory，并在进程内埋一条 DB span（这是边车看不到的那一层）
	clientOrder := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport, otelhttp.WithTracerProvider(tpOrder), spanName("POST /order"))}
	orderMux := http.NewServeMux()
	orderMux.HandleFunc("/order", func(w http.ResponseWriter, r *http.Request) {
		tr := tpOrder.Tracer("order")
		_, dbSpan := tr.Start(r.Context(), "SELECT orders",
			trace.WithAttributes(
				attribute.String("db.system", "mysql"),
				attribute.String("db.operation.name", "SELECT"),
				attribute.String("db.namespace", "shop"),
			))
		time.Sleep(1 * time.Millisecond)
		dbSpan.End()

		if *breakMode == "goroutine" {
			// 反例：异步任务拿 context.Background() 起 span —— 新 trace，父节点丢了
			go func() {
				_, s := tpOrder.Tracer("order").Start(context.Background(), "async.notify")
				time.Sleep(2 * time.Millisecond)
				s.End()
			}()
		}

		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, inv.URL+"/stock", nil)
		resp, err := clientOrder.Do(req) // otelhttp 自动 inject traceparent
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode) // 让 500 向上传递，span 状态才是 ERROR
	})
	order := httptest.NewServer(otelhttp.NewHandler(orderMux, "order", otelhttp.WithTracerProvider(tpOrder), spanName("POST /order")))
	defer order.Close()

	clientGW := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport, otelhttp.WithTracerProvider(tpGW), spanName("POST /checkout"))}
	gwMux := http.NewServeMux()
	gwMux.HandleFunc("/checkout", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1 * time.Millisecond)
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, order.URL+"/order", nil)
		resp, err := clientGW.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
	})
	gw := httptest.NewServer(otelhttp.NewHandler(gwMux, "gateway", otelhttp.WithTracerProvider(tpGW), spanName("POST /checkout")))
	defer gw.Close()

	var wg sync.WaitGroup
	var mu sync.Mutex
	errs := 0
	client := gw.Client()
	for i := 0; i < *n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(gw.URL + "/checkout")
			if err != nil {
				return
			}
			resp.Body.Close()
			if resp.StatusCode >= 500 {
				mu.Lock()
				errs++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	time.Sleep(50 * time.Millisecond) // 等 async.notify 跑完
	fmt.Printf("发送 %d 个请求，其中 5xx %d 个；SDK 采样比例 %.2f\n", *n, errs, *ratio)
}
