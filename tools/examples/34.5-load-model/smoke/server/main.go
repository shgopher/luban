package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// 六种压测共用的靶子：有限并发位 + 可调延迟 + 一条最小下单主链路。
type item struct {
	SKU   string `json:"sku"`
	Stock int    `json:"stock"`
}
type order struct {
	ID    int    `json:"id"`
	SKU   string `json:"sku"`
	Qty   int    `json:"qty"`
	Total int    `json:"total"`
}

func main() {
	port := flag.Int("port", 8080, "监听端口")
	stock := flag.Int("stock", 10, "初始库存；设 0 可演示数据没准备好")
	workers := flag.Int("workers", 8, "并发位；超出的请求排队，用来制造拐点")
	latency := flag.Int("latency", 20, "每个请求的基础耗时（毫秒）")
	flag.Parse()

	var mu sync.Mutex
	current := *stock
	nextID := 0
	orders := map[int]order{}
	delay := time.Duration(*latency) * time.Millisecond
	slots := make(chan struct{}, *workers)

	write := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	serve := func(fn func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			slots <- struct{}{}
			defer func() { <-slots }()
			mu.Lock()
			d := delay
			mu.Unlock()
			time.Sleep(d)
			fn(w, r)
		}
	}

	http.HandleFunc("/healthz", serve(func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]string{"status": "ok"})
	}))
	http.HandleFunc("/readyz", serve(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ready := current > 0
		n := current
		mu.Unlock()
		write(w, 200, map[string]any{"ready": ready, "stock": n})
	}))
	http.HandleFunc("/items", serve(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := current
		mu.Unlock()
		write(w, 200, item{SKU: "sku-1", Stock: n})
	}))
	http.HandleFunc("/orders", serve(func(w http.ResponseWriter, r *http.Request) {
		qty, err := strconv.Atoi(r.URL.Query().Get("qty"))
		if err != nil || qty <= 0 {
			write(w, 400, map[string]string{"error": "qty must be positive integer"})
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if current < qty {
			write(w, 409, map[string]string{"error": "insufficient stock", "stock": strconv.Itoa(current)})
			return
		}
		current -= qty
		nextID++
		o := order{ID: nextID, SKU: "sku-1", Qty: qty, Total: 1000 * qty}
		orders[o.ID] = o
		write(w, 201, o)
	}))
	http.HandleFunc("/orders/", serve(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.URL.Path[len("/orders/"):])
		if err != nil {
			write(w, 400, map[string]string{"error": "bad id"})
			return
		}
		mu.Lock()
		o, ok := orders[id]
		mu.Unlock()
		if !ok {
			write(w, 404, map[string]string{"error": "order not found"})
			return
		}
		write(w, 200, o)
	}))
	http.HandleFunc("/reset", serve(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		current = *stock
		nextID = 0
		orders = map[int]order{}
		mu.Unlock()
		write(w, 200, map[string]string{"status": "reset"})
	}))
	// 破坏性实验用：把延迟临时改大，再改回来；不杀进程也能验证降级。
	http.HandleFunc("/latency", serve(func(w http.ResponseWriter, r *http.Request) {
		ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
		if err != nil || ms < 0 || ms > 2000 {
			write(w, 400, map[string]string{"error": "ms must be 0..2000"})
			return
		}
		mu.Lock()
		delay = time.Duration(ms) * time.Millisecond
		mu.Unlock()
		write(w, 200, map[string]int{"latency_ms": ms})
	}))

	addr := fmt.Sprintf(":%d", *port)
	fmt.Printf("smoke-target listening=%s workers=%d latency_ms=%d initial_stock=%d\n", addr, *workers, *latency, *stock)
	if err := http.ListenAndServe(addr, nil); err != nil {
		panic(err)
	}
}
