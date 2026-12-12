package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type decision struct {
	Result bool `json:"result"`
}

// ask 就是 PEP 的一次请求：把上下文 POST 给 PDP，读回 allow/deny。
func ask(client *http.Client, opaURL string, input map[string]any) (bool, error) {
	body, err := json.Marshal(map[string]any{"input": input})
	if err != nil {
		return false, err
	}
	resp, err := client.Post(opaURL+"/v1/data/zero_trust/allow", "application/json", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var d decision
	if err := json.Unmarshal(raw, &d); err != nil {
		return false, err
	}
	return d.Result, nil
}

func main() {
	opaURL := "http://127.0.0.1:18188"
	if v := os.Getenv("OPA_URL"); v != "" {
		opaURL = v
	}
	mode := os.Getenv("ZT_FAIL_MODE")
	if mode == "" {
		mode = "closed"
	}
	client := &http.Client{Timeout: 2 * time.Second}

	cases := []struct {
		name  string
		input map[string]any
	}{
		{"工资单:健康+5分钟", map[string]any{"resource": "payroll", "action": "read", "user": "lin", "network": "corp", "deviceHealthy": true, "tokenAgeMin": 5}},
		{"工资单:设备不健康", map[string]any{"resource": "payroll", "action": "read", "user": "lin", "network": "corp", "deviceHealthy": false, "tokenAgeMin": 5}},
		{"工资单:令牌30分钟", map[string]any{"resource": "payroll", "action": "read", "user": "lin", "network": "corp", "deviceHealthy": true, "tokenAgeMin": 30}},
		{"工资单:公网来源", map[string]any{"resource": "payroll", "action": "read", "user": "lin", "network": "public", "deviceHealthy": true, "tokenAgeMin": 5}},
		{"公开文档:只读", map[string]any{"resource": "docs", "action": "read", "user": "lin", "network": "corp", "deviceHealthy": true, "tokenAgeMin": 30}},
	}
	fmt.Printf("OPA_URL=%s  ZT_FAIL_MODE=%s\n", opaURL, mode)
	for _, c := range cases {
		start := time.Now()
		allow, err := ask(client, opaURL, c.input)
		cost := time.Since(start).Round(time.Microsecond)
		if err != nil {
			// 降级只覆盖低风险只读资源；工资单即使 fail=open 也拒绝。
			degraded := mode == "open" && c.input["resource"] == "docs"
			fmt.Printf("%-22s PDP_ERROR=%v → fail=%s allow=%t\n", c.name, err, mode, degraded)
			continue
		}
		fmt.Printf("%-22s allow=%-5t cost=%v\n", c.name, allow, cost)
	}
}
