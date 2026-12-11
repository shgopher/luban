package main

// 造真实流量：一部分正常调用、一次超时后的重试、一批没带 key 的请求、一个客户的突发。
// 所有请求都经网关（:8081），这样网关访问日志里才有完整记录。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	kc      = env("KC_BASE", "http://127.0.0.1:8080")
	gateway = env("GATEWAY", "http://127.0.0.1:8081")
	apiBase = env("API_BASE", "http://127.0.0.1:8082")
	realm   = env("KC_REALM", "openapi")
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func token() string {
	resp, err := http.PostForm(kc+"/realms/"+realm+"/protocol/openid-connect/token", url.Values{
		"grant_type": {"client_credentials"}, "client_id": {"server-app"},
		"client_secret": {"server-app-secret"},
	})
	if err != nil {
		fmt.Println("取令牌失败：", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return out["access_token"].(string)
}

func call(tok, apiKey, idem string) (int, string) {
	req, _ := http.NewRequest("POST", gateway+"/v1/orders", strings.NewReader(`{"amount":20000}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	if idem != "" {
		req.Header.Set("X-Idempotency-Key", idem)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

func main() {
	tok := token()
	if resp, err := http.Post(apiBase+"/internal/reset", "application/json", nil); err == nil {
		resp.Body.Close()
	}

	fmt.Println("=== 客户 A：4 次正常下单 + 1 次超时后的重试（同一个幂等键）===")
	for i := 1; i <= 4; i++ {
		c, b := call(tok, "key_A", fmt.Sprintf("idem-A-%d", i))
		fmt.Printf("A 单 %d  -> %d %s\n", i, c, b)
		time.Sleep(1200 * time.Millisecond) // 跨过 1r/s 的限流窗口
	}
	c, b := call(tok, "key_A", "idem-A-1") // 客户端没收到上一次响应，用同一个幂等键重发
	fmt.Printf("A 重试（复用 idem-A-1）-> %d %s\n", c, b)

	fmt.Println("\n=== 没带 API key 的请求：网关直接 401，到不了后端 ===")
	for i := 1; i <= 2; i++ {
		c, b := call(tok, "", "")
		fmt.Printf("裸请求 %d -> %d %s\n", i, c, strings.TrimSpace(b))
	}

	fmt.Println("\n=== 客户 B：一次性打 5 个，触发 1r/s 的突发行限 ===")
	for i := 1; i <= 5; i++ {
		c, _ := call(tok, "key_B", fmt.Sprintf("idem-B-%d", i))
		fmt.Printf("B 突发 %d -> %d\n", i, c)
	}

	resp, err := http.Get(apiBase + "/internal/stats")
	if err != nil {
		fmt.Println("读应用层计数失败：", err)
		return
	}
	bs, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("\n应用层自己数到的：%s", string(bs))
}
