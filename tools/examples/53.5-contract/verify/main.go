// Provider 端契约验证：从 Broker 拉取真实 pact，用真实 handler 回放，
// 把成功/失败结果发布回 Broker（等价 pact-go / pact-provider-verifier 的做法）。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
)

type link struct {
	Href string `json:"href"`
}

type interaction struct {
	Description string `json:"description"`
	Request     struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"request"`
	Response struct {
		Status int            `json:"status"`
		Body   map[string]any `json:"body"`
	} `json:"response"`
}

type pact struct {
	Links        map[string]json.RawMessage `json:"_links"`
	Interactions []interaction              `json:"interactions"`
}

// MatchSubset：契约只声明消费者用到的字段，Provider 多返回字段兼容。
func MatchSubset(want, got any, path string) string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: 类型变了 want=object got=%T", path, got)
		}
		for k, v := range w {
			gv, ok := g[k]
			if !ok {
				return fmt.Sprintf("%s.%s: 缺少字段", path, k)
			}
			if msg := MatchSubset(v, gv, path+"."+k); msg != "" {
				return msg
			}
		}
		return ""
	default:
		if fmt.Sprint(want) != fmt.Sprint(got) {
			return fmt.Sprintf("%s: want %v got %v", path, want, got)
		}
		return ""
	}
}

func main() {
	if len(os.Args) != 5 {
		fmt.Println("用法: verify <pact-url> <provider-version> <provider-body-json> <build-url>")
		os.Exit(2)
	}
	pactURL, providerVersion, providerBody, buildURL := os.Args[1], os.Args[2], os.Args[3], os.Args[4]

	resp, err := http.Get(pactURL)
	if err != nil {
		fmt.Println("拉取 pact 失败:", err)
		os.Exit(2)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Printf("拉取 pact 失败: HTTP %d\n%s\n", resp.StatusCode, raw)
		os.Exit(2)
	}
	var p pact
	if err := json.Unmarshal(raw, &p); err != nil {
		fmt.Println("解析 pact 失败:", err)
		os.Exit(2)
	}
	var publishLink link
	if err := json.Unmarshal(p.Links["pb:publish-verification-results"], &publishLink); err != nil {
		fmt.Println("解析发布结果链接失败:", err)
		os.Exit(2)
	}
	publishURL := publishLink.Href
	if publishURL == "" {
		fmt.Println("pact 里没有发布验证结果的链接")
		os.Exit(2)
	}

	// 真实 HTTP handler：按传入的 provider body 返回，模拟当前 Provider 版本的实现。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/orders/42" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, providerBody)
	}))
	defer srv.Close()

	success := true
	for _, in := range p.Interactions {
		req, _ := http.NewRequest(in.Request.Method, srv.URL+in.Request.Path, nil)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Printf("FAIL %s: %v\n", in.Description, err)
			success = false
			continue
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != in.Response.Status {
			fmt.Printf("FAIL %s: status=%d want=%d\n", in.Description, r.StatusCode, in.Response.Status)
			success = false
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			fmt.Printf("FAIL %s: 响应不是 JSON: %v\n", in.Description, err)
			success = false
			continue
		}
		if msg := MatchSubset(in.Response.Body, got, in.Description); msg != "" {
			fmt.Printf("FAIL %s: %s\n", in.Description, msg)
			success = false
			continue
		}
		fmt.Printf("PASS %s\n", in.Description)
	}

	// 把验证结果发布回 Broker：真实 CI 里 pact-go 也是发这个请求。
	payload, _ := json.Marshal(map[string]any{
		"success":                  success,
		"providerApplicationVersion": providerVersion,
		"buildUrl":                 buildURL,
	})
	preq, _ := http.NewRequest("POST", publishURL, bytes.NewReader(payload))
	preq.Header.Set("Content-Type", "application/json")
	preq.Header.Set("Accept", "application/hal+json")
	pr, err := http.DefaultClient.Do(preq)
	if err != nil {
		fmt.Println("发布验证结果失败:", err)
		os.Exit(2)
	}
	pb, _ := io.ReadAll(pr.Body)
	pr.Body.Close()
	if pr.StatusCode < 200 || pr.StatusCode >= 300 {
		fmt.Printf("发布验证结果失败: HTTP %d %s\n", pr.StatusCode, strings.TrimSpace(string(pb)))
		os.Exit(2)
	}
	fmt.Printf("已发布验证结果: success=%v provider=%s HTTP %d\n", success, providerVersion, pr.StatusCode)
	if !success {
		os.Exit(1)
	}
}
