package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
)

// v1 只有 amount_yuan（元）；v2 只加字段：amount_cents（分）、currency、schema_version。
// 这正是「只加不改」的向后兼容变更：旧字段仍在，语义不变。
type order struct {
	ID            int    `json:"id"`
	AmountYuan    int    `json:"amount_yuan"`
	AmountCents   int    `json:"amount_cents,omitempty"`
	Currency      string `json:"currency,omitempty"`
	SchemaVersion int    `json:"schema_version,omitempty"`
}

func main() {
	version := flag.Int("version", 1, "1=v1 old, 2=v2 new")
	port := flag.Int("port", 8080, "listen port")
	flag.Parse()

	http.HandleFunc("/order/42", func(w http.ResponseWriter, r *http.Request) {
		o := order{ID: 42, AmountYuan: 100}
		if *version == 2 {
			o.AmountCents = 10000
			o.Currency = "CNY"
			o.SchemaVersion = 2
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(o)
	})
	fmt.Printf("svc v%d listening on :%d\n", *version, *port)
	http.ListenAndServe(fmt.Sprintf(":%d", *port), nil)
}
