// 运行时对拍：同一份「旧客户端二进制」，分别打 /v1 与 /v2。
// oasdiff 在 CI 里说「这三处会坏」，这里让它们真的坏一次，看错误长什么样。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
)

// oldOrder 是 v1 时代编译进 App 的结构体，用户不会因为服务端升级就换包。
type oldOrder struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
	Status string `json:"status"`
	Remark string `json:"remark"`
}

// v2 的创建请求要求 amount 是字符串、created_at 必填。
type v2Create struct {
	Amount    string `json:"amount"`
	CreatedAt string `json:"created_at"`
}

func newServer() *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /v1/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"o-1","amount":1234,"status":"paid","remark":"加急"}`)
	})
	mux.HandleFunc("GET /v2/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"o-1","amount":"1234","status":"paid","created_at":"2026-12-11T10:00:00Z"}`)
	})
	mux.HandleFunc("POST /v2/orders", func(w http.ResponseWriter, r *http.Request) {
		var req v2Create
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CreatedAt == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":"MISSING_CREATED_AT","message":"created_at is required"}}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	// 已弃用但还在服务：弃用状态必须在运行时也可见，不能只写在文档里。
	mux.HandleFunc("POST /v1/orders/{id}/remark", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Deprecation", "true")
		w.Header().Set("Sunset", "Wed, 30 Jun 2027 00:00:00 GMT")
		w.Header().Set("Link", `</v2/orders/{id}>; rel="successor-version"`)
		w.WriteHeader(http.StatusAccepted)
	})
	return httptest.NewServer(mux)
}

// noProxy：本机回环不走环境变量里的代理，否则会隧道到外面去。
func noProxy() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil}}
}

func main() {
	srv := newServer()
	defer srv.Close()
	c := noProxy()

	fmt.Println("=== 1. 旧客户端读 /v1/orders/o-1 ===")
	var got oldOrder
	req, _ := http.NewRequest("GET", srv.URL+"/v1/orders/o-1", nil)
	resp, err := c.Do(req)
	check(err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("  HTTP %d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
	if err := json.Unmarshal(body, &got); err != nil {
		fmt.Println("  解析失败：", err)
	} else {
		fmt.Printf("  解析成功：id=%s amount=%d status=%s remark=%s\n", got.ID, got.Amount, got.Status, got.Remark)
	}

	fmt.Println("\n=== 2. 同一份旧客户端读 /v2/orders/o-1（amount 从 int64 改成 string）===")
	req, _ = http.NewRequest("GET", srv.URL+"/v2/orders/o-1", nil)
	resp, err = c.Do(req)
	check(err)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("  HTTP %d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
	var got2 oldOrder
	if err := json.Unmarshal(body, &got2); err != nil {
		fmt.Println("  解析失败：", err)
		fmt.Printf("  客户端看到的是：amount 读成 %d，status=%q\n", got2.Amount, got2.Status)
	}

	fmt.Println("\n=== 3. 旧客户端 POST /v2/orders（不知道有 created_at）===")
	oldBody := []byte(`{"amount":"1234"}`) // 还是 v1 的思维方式，只是把数字写成了字符串
	req, _ = http.NewRequest("POST", srv.URL+"/v2/orders", bytes.NewReader(oldBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = c.Do(req)
	check(err)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("  HTTP %d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))

	fmt.Println("\n=== 4. 弃用中的 /v1/orders/o-1/remark 还在服务，但响应头有日落时间 ===")
	req, _ = http.NewRequest("POST", srv.URL+"/v1/orders/o-1/remark", bytes.NewReader([]byte(`{"text":"再催一次"}`)))
	resp, err = c.Do(req)
	check(err)
	resp.Body.Close()
	fmt.Printf("  HTTP %d\n", resp.StatusCode)
	for _, h := range []string{"Deprecation", "Sunset", "Link"} {
		fmt.Printf("  %s: %s\n", h, resp.Header.Get(h))
	}

	fmt.Println("\n=== 5. v2 出问题时的止血路径：/v1 原地不动，把流量切回去即可 ===")
	req, _ = http.NewRequest("GET", srv.URL+"/v1/orders/o-1", nil)
	resp, err = c.Do(req)
	check(err)
	resp.Body.Close()
	fmt.Printf("  HTTP %d（同一个进程里两套版本并存，回滚 = 改一行路由）\n", resp.StatusCode)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
