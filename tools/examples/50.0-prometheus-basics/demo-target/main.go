// 生产版被抓目标：一个只暴露 /metrics 的最小 Go 程序。
// 不用任何第三方库——Prometheus 抓的就是纯文本，库只是帮你拼文本、管线程安全。
//
// 运行：go build -o demo-target main.go && ./demo-target
// 验证：curl 127.0.0.1:9091/metrics；curl 127.0.0.1:9091/hit 给计数 +1
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
)

var (
	mu      sync.Mutex
	counter int64 // demo_requests_total：业务计数器，只增不减
)

func main() {
	http.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		v := counter
		mu.Unlock()
		// HELP/TYPE 两行是约定：告诉抓取方这个名字的含义和类型
		fmt.Fprintln(w, "# HELP demo_requests_total Total number of demo requests.")
		fmt.Fprintln(w, "# TYPE demo_requests_total counter")
		fmt.Fprintf(w, "demo_requests_total %d\n", v)
	})
	http.HandleFunc("/hit", func(_ http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		counter++
		mu.Unlock()
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "9091"
	}
	if _, err := strconv.Atoi(port); err != nil {
		log.Fatalf("PORT 必须是数字，收到 %q", port)
	}
	log.Printf("demo-target listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
