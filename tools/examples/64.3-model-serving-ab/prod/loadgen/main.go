// 64.3 生产版：压测/验证客户端。统计状态码、命中模型版本，以及是否越过 0.3% 错误率护栏。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:10000/predict", "target url")
	n := flag.Int("n", 200, "requests")
	canary := flag.String("canary", "", "send x-canary header")
	flag.Parse()

	body := []byte(`{"features":[2.0,3.0]}`)
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: 32},
	}
	models := map[string]int{}
	status := map[int]int{}
	for i := 0; i < *n; i++ {
		req, _ := http.NewRequest("POST", *url, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-user-id", fmt.Sprintf("u-%04d", i))
		if *canary != "" {
			req.Header.Set("x-canary", *canary)
		}
		resp, err := client.Do(req)
		if err != nil {
			status[0]++
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		status[resp.StatusCode]++
		if resp.StatusCode == http.StatusOK {
			var out struct {
				Model string `json:"model"`
			}
			if json.Unmarshal(b, &out) == nil {
				models[out.Model]++
			}
		}
	}
	fmt.Printf("requests=%d status=%v models=%v\n", *n, status, models)
	if ok := status[http.StatusOK]; ok > 0 || *n > 0 {
		errPct := float64(*n-ok) / float64(*n) * 100
		verdict := "OK"
		if errPct > 0.30 {
			verdict = "BREACH -> rollback"
		}
		fmt.Printf("error_rate=%.2f%% guardrail=0.30%% verdict=%s\n", errPct, verdict)
	}
}