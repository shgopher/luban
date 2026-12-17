package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
)

// legacyPrice 旧系统里的计费函数：满 100 元减 20 元，会员再打 9 折，分以下截断。
func legacyPrice(amount int, vip bool) int {
	if amount >= 10000 {
		amount -= 2000
	}
	if vip {
		amount = amount * 90 / 100
	}
	return amount
}

func main() {
	http.HandleFunc("/price", func(w http.ResponseWriter, r *http.Request) {
		amount, _ := strconv.Atoi(r.URL.Query().Get("amount"))
		vip := r.URL.Query().Get("vip") == "true"
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Source", "legacy")
		json.NewEncoder(w).Encode(map[string]any{
			"amount": amount, "vip": vip, "price": legacyPrice(amount, vip),
		})
	})
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}