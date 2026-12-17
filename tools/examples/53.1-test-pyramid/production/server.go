package pyramid

import (
	"encoding/json"
	"net/http"
)

// Order 是一笔订单：金额由纯函数 Total 算出。
type Order struct {
	ID    int    `json:"id"`
	SKU   string `json:"sku"`
	Qty   int    `json:"qty"`
	Total int    `json:"total"`
}

// NewAPI 组装真实的 HTTP 路由。集成层用 httptest 起真 TCP 服务打它，
// 端到端层把它接到完整链路 —— 两层共用同一个 handler，只有启动方式不同。
func NewAPI() http.Handler {
	mux := http.NewServeMux()
	orders := map[int]Order{}
	next := 0
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			SKU string `json:"sku"`
			Qty int    `json:"qty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Qty <= 0 || in.SKU == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		next++
		o := Order{ID: next, SKU: in.SKU, Qty: in.Qty, Total: Total(1000, in.Qty)}
		orders[o.ID] = o
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(o)
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := 0
		for _, c := range r.PathValue("id") {
			if c < '0' || c > '9' {
				http.Error(w, "bad id", http.StatusBadRequest)
				return
			}
			id = id*10 + int(c-'0')
		}
		o, ok := orders[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(o)
	})
	return mux
}
