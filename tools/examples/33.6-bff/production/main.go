package main

// 生产版演示：两个真实下游 HTTP 服务 + 一个 BFF，各监听一个本地端口。
// 一条 `go run .` 就能看到聚合、字段裁剪、超时降级、500 降级与可退开关的真实回显。
// 约定：三个服务都在本机 127.0.0.1，用真实 HTTP 调用（不是函数调用、不是内存 map）。

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

const (
	productAddr = "127.0.0.1:18081" // 商品服务
	reviewAddr  = "127.0.0.1:18082" // 评价服务
	bffAddr     = "127.0.0.1:18080" // BFF
	timeout     = 200 * time.Millisecond
)

// 客户端 Transport 显式禁用代理，避免本机 HTTP_PROXY 影响 127.0.0.1。
var client = &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: timeout}

// 外层演示请求用更长的超时，否则 BFF 还没降级返回，调用方先超时了（级联超时）。
var outerClient = &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Second}

type product struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Price int    `json:"price"`
	Stock int    `json:"stock"`
	Color string `json:"color"`
}

func getJSON(url string, out interface{}) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func main() {
	// 下游 A：商品服务。product 正常；product?broken=1 返回 500。
	muxA := http.NewServeMux()
	muxA.HandleFunc("/product", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("broken") == "1" {
			http.Error(w, "product db down", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(product{
			ID: "SKU-1", Name: "保温杯", Desc: "316 不锈钢，500ml，双层真空隔热，重量 320g",
			Price: 12900, Stock: 37, Color: "墨绿",
		})
	})

	// 下游 B：评价服务。review?slow=1 睡 700ms，超过 BFF 的 200ms 超时。
	muxB := http.NewServeMux()
	muxB.HandleFunc("/review", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("slow") == "1" {
			time.Sleep(700 * time.Millisecond)
		}
		json.NewEncoder(w).Encode([]map[string]string{
			{"user": "u1", "text": "保温效果不错"},
			{"user": "u2", "text": "颜色比图片深一点"},
		})
	})

	// BFF：只回移动端点首屏需要的三个字段，评价只取一条摘要。
	muxC := http.NewServeMux()
	muxC.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("DIRECT") == "1" { // 可退：关掉聚合，告诉客户端直连
			http.Error(w, "BFF disabled, call services directly", http.StatusServiceUnavailable)
			return
		}
		// 两个下游并行调用：一个慢不能拖住另一个（这是 BFF 聚合的要点）。
		type pres struct {
			p   product
			err error
		}
		type rres struct {
			rs  []map[string]string
			err error
		}
		pc := make(chan pres, 1)
		rc := make(chan rres, 1)
		go func() {
			var p product
			err := getJSON("http://"+productAddr+"/product?"+r.URL.RawQuery, &p)
			pc <- pres{p, err}
		}()
		go func() {
			var rs []map[string]string
			err := getJSON("http://"+reviewAddr+"/review?"+r.URL.RawQuery, &rs)
			rc <- rres{rs, err}
		}()
		pr, rr := <-pc, <-rc
		degraded := false
		p := pr.p
		if pr.err != nil {
			degraded = true
			fmt.Printf("  [BFF] 商品调用失败: %v\n", pr.err)
			p = product{ID: "SKU-1", Name: "保温杯（兜底）"}
		}
		var reviews []map[string]string
		if rr.err != nil {
			degraded = true // 评价拿不到就留空，不阻塞首屏
			fmt.Printf("  [BFF] 评价调用失败: %v\n", rr.err)
			reviews = nil
		} else {
			reviews = rr.rs
		}
		first := ""
		if len(reviews) > 0 {
			first = reviews[0]["text"]
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": p.ID, "name": p.Name,
			"price": p.Price, "review": first, "degraded": degraded,
		})
	})

	for _, s := range []*http.Server{
		{Addr: productAddr, Handler: muxA},
		{Addr: reviewAddr, Handler: muxB},
		{Addr: bffAddr, Handler: muxC},
	} {
		go func(s *http.Server) {
			ln, err := net.Listen("tcp", s.Addr)
			if err != nil {
				fmt.Println("listen error:", err)
				return
			}
			http.Serve(ln, s.Handler)
		}(s)
	}
	time.Sleep(150 * time.Millisecond) // 等三个端口起来

	cases := []struct{ name, url string }{
		{"正常", "http://" + bffAddr + "/home"},
		{"评价超时", "http://" + bffAddr + "/home?slow=1"},
		{"商品 500", "http://" + bffAddr + "/home?broken=1"},
	}
	for _, c := range cases {
		resp, err := outerClient.Get(c.url)
		if err != nil {
			fmt.Printf("[%s] 请求失败: %v\n", c.name, err)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("[%s] %d %s", c.name, resp.StatusCode, body)
	}
}
