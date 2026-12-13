package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// 新客户端认识 v2 的全部字段；读 v1 时 amount_cents 不存在，必须有默认值。
type order struct {
	ID            int    `json:"id"`
	AmountYuan    int    `json:"amount_yuan"`
	AmountCents   int    `json:"amount_cents"`
	Currency      string `json:"currency"`
	SchemaVersion int    `json:"schema_version"`
}

func main() {
	url := flag.String("url", "http://127.0.0.1:18080/order/42", "target URL")
	mode := flag.String("mode", "tolerant", "tolerant | strict | nodefault")
	ver := flag.String("header", "2", "X-Api-Version value; empty means no header")
	flag.Parse()

	req, err := http.NewRequest("GET", *url, nil)
	if err != nil {
		fmt.Println("build request failed:", err)
		return
	}
	if *ver != "" {
		req.Header.Set("X-Api-Version", *ver)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("GET failed:", err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("HTTP %d | body=%s\n", resp.StatusCode, strings.TrimSpace(string(body)))

	// oldstrict 模拟旧版客户端：它的结构体里根本没有 v2 的新字段。
	if *mode == "oldstrict" {
		var old struct {
			ID         int `json:"id"`
			AmountYuan int `json:"amount_yuan"`
		}
		dec := json.NewDecoder(strings.NewReader(string(body)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&old); err != nil {
			fmt.Printf("decode[oldstrict] FAILED: %v\n", err)
		} else {
			fmt.Printf("decode[oldstrict] OK: id=%d amount_yuan=%d\n", old.ID, old.AmountYuan)
		}
		return
	}

	var o order
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if *mode == "strict" {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&o); err != nil {
		fmt.Printf("decode[%s] FAILED: %v\n", *mode, err)
		return
	}
	payable := o.AmountCents
	if payable == 0 && *mode != "nodefault" {
		payable = o.AmountYuan * 100 // 缺字段用默认值：把元换算成分
	}
	fmt.Printf("decode[%s] OK: id=%d payable_cents=%d currency=%q schema=%d\n",
		*mode, o.ID, payable, o.Currency, o.SchemaVersion)
}
