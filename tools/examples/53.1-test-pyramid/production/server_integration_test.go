//go:build integration

package pyramid

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 集成层：用真实 TCP + 真实路由 + 真实 JSON 编解码验证「模块拼起来对不对」。
// httptest 起的是真 HTTP 服务，不是 mock；这里才开始付起服务的成本（秒级）。
func TestOrderIntegration(t *testing.T) {
	srv := httptest.NewServer(NewAPI())
	defer srv.Close()

	// 1. 真发一个 POST，验证路由、状态码、金额计算拼起来是对的。
	resp, err := http.Post(srv.URL+"/orders", "application/json",
		bytes.NewBufferString(`{"sku":"book","qty":3}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", resp.StatusCode)
	}
	var o Order
	if err := json.NewDecoder(resp.Body).Decode(&o); err != nil {
		t.Fatal(err)
	}
	// 单价 1000、数量 3 应走 9 折 -> 2700。
	if o.Total != 2700 {
		t.Errorf("total: got %d, want 2700", o.Total)
	}

	// 2. 真发一个 GET，验证写进去的数据能按 ID 读回来。
	got, err := http.Get(srv.URL + "/orders/1")
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	if got.StatusCode != http.StatusOK {
		t.Fatalf("get: got %d, want 200", got.StatusCode)
	}
}
