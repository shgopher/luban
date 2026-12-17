package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
)

// modernPrice 是按规格重写的新计费：满 100 元减 20 元，会员再打 9 折，分以下截断。
func modernPrice(amount int, vip bool) int {
	if amount >= 10000 {
		amount -= 2000
	}
	if vip {
		amount = amount * 90 / 100
	}
	return amount
}

// buggyPrice 模拟一次把 >= 写成 > 的发布，只在 BUGGY=1 时启用。
func buggyPrice(amount int, vip bool) int {
	if amount > 10000 {
		amount -= 2000
	}
	if vip {
		amount = amount * 90 / 100
	}
	return amount
}

func priceOf(amount int, vip bool) int {
	if os.Getenv("BUGGY") == "1" {
		return buggyPrice(amount, vip)
	}
	return modernPrice(amount, vip)
}

func main() {
	http.HandleFunc("/price", func(w http.ResponseWriter, r *http.Request) {
		amount, _ := strconv.Atoi(r.URL.Query().Get("amount"))
		vip := r.URL.Query().Get("vip") == "true"
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Source", "modern")
		json.NewEncoder(w).Encode(map[string]any{
			"amount": amount, "vip": vip, "price": priceOf(amount, vip),
		})
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	http.ListenAndServe(":"+port, nil)
}