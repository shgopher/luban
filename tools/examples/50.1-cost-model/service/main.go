// 50.1 生产版：一个真实 Go 服务，用 client_golang 暴露可控基数的指标。
//
// 默认 5 route × 4 code × 10 region = 200 条序列；
// 加一个 tenant 标签（-tenant-count 100）后序列数 ×100 = 20 000 条。
// 每秒给每条序列 +1..3，模拟真实流量增长，让 TSDB 里的值会变。
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	addr := flag.String("addr", ":9101", "监听地址")
	tenants := flag.Int("tenant-count", 0, "tenant 标签取值个数；0 表示不加该标签")
	routes := flag.Int("route-count", 5, "route 取值个数")
	codes := flag.Int("code-count", 4, "code 取值个数")
	regions := flag.Int("region-count", 10, "region 取值个数")
	flag.Parse()

	reg := prometheus.NewRegistry()
	metric := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "order_requests_total",
		Help: "订单入口按路由、状态码、地域、租户分类的请求数",
	}, []string{"route", "code", "region", "tenant"})

	tenantVals := []string{"none"}
	if *tenants > 0 {
		tenantVals = make([]string, 0, *tenants)
		for i := 0; i < *tenants; i++ {
			tenantVals = append(tenantVals, fmt.Sprintf("t%03d", i))
		}
	}
	codeVals := []string{"200", "201", "404", "500"}
	regionVals := make([]string, 0, *regions)
	for i := 0; i < *regions; i++ {
		regionVals = append(regionVals, fmt.Sprintf("r%02d", i))
	}

	// 预先把每条序列都创建出来，这样 /metrics 的序列数 = 路由×状态码×地域×租户
	var all []prometheus.Counter
	for r := 0; r < *routes; r++ {
		for c := 0; c < *codes && c < len(codeVals); c++ {
			for g := 0; g < *regions; g++ {
				for _, t := range tenantVals {
					ctr := metric.WithLabelValues(fmt.Sprintf("/api/r%d", r), codeVals[c], regionVals[g], t)
					ctr.Add(1)
					all = append(all, ctr)
				}
			}
		}
	}
	reg.MustRegister(metric)

	go func() {
		rng := rand.New(rand.NewSource(1))
		for range time.Tick(time.Second) {
			for _, ctr := range all {
				ctr.Add(float64(1 + rng.Intn(3)))
			}
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	fmt.Printf("serving %s series=%d (route=%d code=%d region=%d tenant=%d)\n",
		*addr, len(all), *routes, *codes, *regions, len(tenantVals))
	if err := http.ListenAndServe(*addr, mux); err != nil {
		panic(err)
	}
}
