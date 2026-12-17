//go:build e2e

package pyramid

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 端到端层：从「用户下单」到「读回订单」走完整一条 HTTP 链路，
// 刻意加一个真实等待来模拟外部系统时延，让分钟级成本可见。
// 只保留少数关键旅程——E2E 多了会把 CI 拖垮（见正文反馈预算）。
func TestBuyJourneyE2E(t *testing.T) {
	srv := httptest.NewServer(NewAPI())
	defer srv.Close()

	// 下单：真 HTTP POST。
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

	// 模拟一次外部系统的真实等待（支付回调），让这一层的耗时量级可见。
	time.Sleep(200 * time.Millisecond)

	// 读回：验证整条链路后数据仍一致。
	got, err := http.Get(srv.URL + "/orders/1")
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	var back Order
	if err := json.NewDecoder(got.Body).Decode(&back); err != nil {
		t.Fatal(err)
	}
	if back.ID != o.ID || back.Total != o.Total {
		t.Errorf("roundtrip mismatch: create=%+v read=%+v", o, back)
	}
}
