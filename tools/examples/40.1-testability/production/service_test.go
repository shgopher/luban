package payment

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var testTime = time.Date(2026, 10, 24, 15, 0, 0, 0, time.UTC)

func TestPayHTTPSuccess(t *testing.T) {
	calls := 0
	gwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"txn_id":"txn-A1001"}`)
	}))
	defer gwSrv.Close()

	svc := NewService(fixedClock{t: testTime}, NewHTTPGateway(gwSrv.URL, time.Second))
	api := httptest.NewServer(Handler(svc))
	defer api.Close()

	resp, err := api.Client().Post(api.URL+"/pay", "application/json",
		strings.NewReader(`{"order_id":"A1001","amount":1000,"rate":0.1}`))
	if err != nil {
		t.Fatalf("POST /pay 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var got PaidOrder
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if got.Amount != 1100 || got.TxnID != "txn-A1001" || !got.PaidAt.Equal(testTime) {
		t.Fatalf("got = %+v, want amount=1100 txn=txn-A1001 paid_at=%v", got, testTime)
	}
	if calls != 1 {
		t.Fatalf("网关调用次数 = %d, want 1", calls)
	}
}

func TestPayHTTPGatewayFailure(t *testing.T) {
	calls := 0
	gwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "busy", http.StatusInternalServerError)
	}))
	defer gwSrv.Close()

	svc := NewService(fixedClock{t: testTime}, NewHTTPGateway(gwSrv.URL, time.Second))
	api := httptest.NewServer(Handler(svc))
	defer api.Close()

	resp, err := api.Client().Post(api.URL+"/pay", "application/json",
		strings.NewReader(`{"order_id":"A1002","amount":1000,"rate":0.1}`))
	if err != nil {
		t.Fatalf("POST /pay 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
	if calls != 1 {
		t.Fatalf("网关调用次数 = %d, want 1", calls)
	}
}

func TestPayHTTPRejectsBadAmount(t *testing.T) {
	calls := 0
	gwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"txn_id":"不应调用"}`)
	}))
	defer gwSrv.Close()

	svc := NewService(fixedClock{t: testTime}, NewHTTPGateway(gwSrv.URL, time.Second))
	api := httptest.NewServer(Handler(svc))
	defer api.Close()

	resp, err := api.Client().Post(api.URL+"/pay", "application/json",
		strings.NewReader(`{"order_id":"A1003","amount":0,"rate":0.1}`))
	if err != nil {
		t.Fatalf("POST /pay 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if calls != 0 {
		t.Fatalf("非法金额不应调用网关，实际调用 %d 次", calls)
	}
}
