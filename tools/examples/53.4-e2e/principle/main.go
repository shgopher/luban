// 原理版：用真 HTTP + 真路由 + 真编解码演示一条跨服务 E2E 怎么动。
// 不装浏览器、不装数据库，go run 就能跑；数字确定，三端逐字一致。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
)

// ---- 第一件：flake 的乘法（回答"为什么重跑到绿不解决问题"）----
func flakeTable() {
	p := 0.05
	fmt.Println("[flake 乘法] 单条 flake 率 p=5%，n 条套件一次全绿的概率 = (1-p)^n")
	for _, n := range []int{3, 10, 20, 30} {
		green := math.Pow(1-p, float64(n))
		fmt.Printf("  n=%2d  全绿 %.1f%%  至少红一条 %.1f%%\n", n, green*100, (1-green)*100)
	}
}

type order struct {
	ID    int    `json:"id"`
	SKU   string `json:"sku"`
	Qty   int    `json:"qty"`
	Total int    `json:"total"` // 分
}

// ---- 第二件：两个真服务，订单服务创建时要真 HTTP 调库存服务 ----
func inventory() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			SKU string `json:"sku"`
			Qty int    `json:"qty"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.SKU == "book" && in.Qty <= 5 { // book 只有 5 件库存
			w.WriteHeader(http.StatusNoContent) // 204 预留成功
			return
		}
		http.Error(w, "out of stock", http.StatusConflict) // 409 库存不足
	}))
}

func orders(inv string) *httptest.Server {
	mux := http.NewServeMux()
	next, store := 0, map[int]order{}
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var in struct {
			SKU string `json:"sku"`
			Qty int    `json:"qty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Qty <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest) // 400
			return
		}
		// 真 TCP 调用库存服务：这条缝就是 E2E 要覆盖的东西
		body, _ := json.Marshal(in)
		resp, err := http.Post(inv+"/reserve", "application/json", bytes.NewReader(body))
		if err != nil {
			http.Error(w, "inventory down", http.StatusBadGateway)
			return
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}
		next++
		o := order{ID: next, SKU: in.SKU, Qty: in.Qty, Total: 1000 * in.Qty}
		store[o.ID] = o
		w.WriteHeader(http.StatusCreated) // 201
		_ = json.NewEncoder(w).Encode(o)
	})
	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/orders/"))
		o, ok := store[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(o)
	})
	return httptest.NewServer(mux)
}

// 断言落在"用户可见结果"：状态码 + 金额 + 数量，不是"某函数被调用"
func check(label string, got int, want int, body string) string {
	status := "PASS"
	if got != want {
		status = "FAIL"
	}
	return fmt.Sprintf("  [%s] %-22s got=%d want=%d  body=%s", status, label, got, want, body)
}

func main() {
	flakeTable()
	fmt.Println("[E2E 旅程] 跨服务：用户下单 → 订单服务 → 库存预留 → 回读订单")

	inv := inventory()
	api := orders(inv.URL)
	defer inv.Close()
	defer api.Close()

	// Given 造前置；When 只做一个动作：POST 下单
	resp, err := http.Post(api.URL+"/orders", "application/json",
		strings.NewReader(`{"sku":"book","qty":2}`))
	if err != nil {
		panic(err)
	}
	var created order
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	fmt.Println(check("POST /orders → 201", resp.StatusCode, 201, fmt.Sprintf("total=%d", created.Total)))

	// Then 断言用户可见结果：金额=单价×数量，且能从 GET 读回
	got, err := http.Get(api.URL + "/orders/" + strconv.Itoa(created.ID))
	if err != nil {
		panic(err)
	}
	var readback order
	_ = json.NewDecoder(got.Body).Decode(&readback)
	got.Body.Close()
	fmt.Println(check("GET 回读 total", readback.Total, 2000, fmt.Sprintf("qty=%d", readback.Qty)))

	// 失败路径 1：数量非法 → 400，走不到库存
	bad, _ := http.Post(api.URL+"/orders", "application/json", strings.NewReader(`{"sku":"book","qty":0}`))
	fmt.Println(check("qty=0 → 400", bad.StatusCode, 400, "bad request"))
	bad.Body.Close()

	// 失败路径 2：库存只有 5 件，买 6 件 → 409 冲突
	oos, _ := http.Post(api.URL+"/orders", "application/json", strings.NewReader(`{"sku":"book","qty":6}`))
	fmt.Println(check("qty=6 → 409", oos.StatusCode, 409, "out of stock"))
	oos.Body.Close()
}
