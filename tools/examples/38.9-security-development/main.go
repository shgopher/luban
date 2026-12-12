package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
)

// stage 是“一道闸”：能发现多少、修一个缺陷要多久、误报让多少真告警被忽略。
type stage struct {
	name  string
	catch float64
	hours float64
	miss  float64
}

func (s stage) effective() float64 { return s.catch * (1 - s.miss) }

// run 把 1000 个潜在缺陷依次送过五道闸，打印每道闸拦下多少、花多少工时。
func run(name string, stages []stage) (int, float64) {
	left, total := 1000.0, 0.0
	fmt.Println(name)
	for _, s := range stages {
		found := left * s.effective()
		left -= found
		cost := found * s.hours
		total += cost
		fmt.Printf("  %-22s found=%6.1f left=%6.1f cost=%7.0f\n", s.name, found, left, cost)
	}
	return int(left + 0.5), total
}

func cost() {
	shift := []stage{
		{"需求/设计", 0.30, 2, 0.10},
		{"编码", 0.35, 10, 0.25},
		{"CI", 0.40, 20, 0.20},
		{"预发", 0.45, 60, 0.10},
		{"生产", 0.70, 200, 0.00},
	}
	end := []stage{{"需求/设计", 0, 2, 0}, {"编码", 0, 10, 0.25}, {"CI", 0, 20, 0.20},
		{"预发", 0.55, 60, 0.10}, {"生产", 0.70, 200, 0}}
	noisy := []stage{{"需求/设计", 0.10, 2, 0.10}, {"编码", 0.35, 10, 0.80},
		{"CI", 0.40, 20, 0.20}, {"预发", 0.45, 60, 0.10}, {"生产", 0.70, 200, 0}}

	escapedA, hoursA := run("A 左移", shift)
	fmt.Println()
	escapedB, hoursB := run("B 只在预发扫", end)
	fmt.Println()
	escapedC, hoursC := run("C SAST 误报 80%", noisy)
	fmt.Printf("\n汇总: A=%d/%.0fh B=%d/%.0fh(%.2fx) C=%d/%.0fh(%.2fx)\n",
		escapedA, hoursA, escapedB, hoursB, hoursB/hoursA, escapedC, hoursC, hoursC/hoursA)
}

// sast 是教学用的最小扫描器：只读源码文本，找“SQL 字符串 + 变量拼接”。
// 它故意很笨；真实 SAST 要走数据流，生产版用 gosec。
func sast() {
	src := "func query(name string) {\n" +
		"    q := \"SELECT id FROM users WHERE name = '\" + name + \"'\"\n" +
		"    _ = q\n" +
		"}\n"
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "SELECT") && strings.Contains(line, "name +") {
			fmt.Printf("issue L%d: possible SQL concatenation\n", i+1)
		}
	}
}

// dast 对“已经跑起来的服务”发真实 HTTP 请求，只看外部能看到的响应码。
func dast() {
	mux := http.NewServeMux()
	mux.HandleFunc("/internal/order/export", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal") != "1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	for _, hdr := range []string{"", "1"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/internal/order/export", nil)
		if hdr != "" {
			req.Header.Set("X-Internal", hdr)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Println("request failed:", err)
			continue
		}
		fmt.Printf("X-Internal=%q -> %d\n", hdr, resp.StatusCode)
		resp.Body.Close()
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: go run . cost|sast|dast")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "cost":
		cost()
	case "sast":
		sast()
	case "dast":
		dast()
	default:
		fmt.Println("unknown command:", os.Args[1])
		os.Exit(2)
	}
}
