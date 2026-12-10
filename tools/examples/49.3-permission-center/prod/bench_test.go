package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/casbin/casbin/v2"
)

func mustEnforcer(tb testing.TB) *casbin.Enforcer {
	tb.Helper()
	e, err := casbin.NewEnforcer(filepath.Join(".", "model.conf"), filepath.Join(".", "policy.csv"))
	if err != nil {
		tb.Fatalf("new enforcer: %v", err)
	}
	return e
}

// BenchmarkEnforce：库内嵌 PDP，判定只走内存
func BenchmarkEnforce(b *testing.B) {
	e := mustEnforcer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if ok, err := e.Enforce("u-alice", "t-001", "order", "read"); err != nil || !ok {
			b.Fatalf("unexpected: ok=%v err=%v", ok, err)
		}
	}
}

// BenchmarkHTTPEnforce：独立 PDP 服务，本机回环上的一次 HTTP 往返
// 真实跨机还要加 RTT（同可用区约 0.3–1ms），这里测的是协议 + 框架开销的下界
func BenchmarkHTTPEnforce(b *testing.B) {
	e := mustEnforcer(b)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p := bytes.Split(body, []byte(","))
		if len(p) != 4 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		ok, err := e.Enforce(string(p[0]), string(p[1]), string(p[2]), string(p[3]))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, ok)
	}))
	defer srv.Close()

	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	payload := []byte("u-alice,t-001,order,read")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := client.Post(srv.URL, "text/plain", bytes.NewReader(payload))
		if err != nil {
			b.Fatalf("post: %v", err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}
