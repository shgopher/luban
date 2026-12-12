package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestBoundaryRender 用真实 net/http 请求验证边界渲染：
// 状态码、reason、message 三处与契约一致，且响应体只写一次（Decoder 后无残留）。
func TestBoundaryRender(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantReason string
	}{
		{"包装两层的业务错误", fmt.Errorf("handler: %w", fmt.Errorf("store: %w", ErrUserNotFound)), 404, "NotFound.UserNotFound"},
		{"未知错误兜底", fmt.Errorf("connect: %w", fmt.Errorf("dial tcp 10.0.0.8:3306: connection refused")), 500, "InternalError"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/user/42", nil)
			handler(func() error { return c.err }).ServeHTTP(rec, req)

			if rec.Code != c.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, c.wantStatus)
			}
			var body map[string]string
			dec := json.NewDecoder(rec.Body)
			if err := dec.Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["reason"] != c.wantReason {
				t.Fatalf("reason = %q, want %q", body["reason"], c.wantReason)
			}
			if body["message"] == "" {
				t.Fatal("message 不应为空")
			}
			if dec.More() {
				t.Fatal("响应体出现第二份 JSON：边界渲染不止一次")
			}
		})
	}
}
