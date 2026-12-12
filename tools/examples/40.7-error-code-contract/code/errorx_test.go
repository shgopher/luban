package main

import (
	"errors"
	"fmt"
	"testing"
)

// TestContract 验证：直接返回、%w 包装、401、未知错误四条路径都能给出确定契约。
func TestContract(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantReason string
	}{
		{"直接返回业务错误", ErrUserNotFound, 404, "NotFound.UserNotFound"},
		{"包装后仍是 404", fmt.Errorf("query user: %w", ErrUserNotFound), 404, "NotFound.UserNotFound"},
		{"未鉴权", ErrPasswordWrong, 401, "Unauthenticated.PasswordIncorrect"},
		{"未知错误不外泄内部信息", errors.New("dial tcp 10.0.0.8:3306: connection refused"), 500, "InternalError"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := render(c.err)
			if status != c.wantStatus || body["reason"] != c.wantReason {
				t.Fatalf("got (%d,%s), want (%d,%s)", status, body["reason"], c.wantStatus, c.wantReason)
			}
		})
	}
}

// TestReasonStability 验证：已发布的 reason 非空、不重复。
func TestReasonStability(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range []*ErrorX{ErrInternal, ErrBind, ErrUserNotFound, ErrPasswordWrong} {
		if e.Reason == "" || seen[e.Reason] {
			t.Fatalf("reason 缺失或重复: %q", e.Reason)
		}
		seen[e.Reason] = true
	}
}

// TestWrapDepth 验证：包两层仍取到 404；换成 %v 则链断、兜底 500。
func TestWrapDepth(t *testing.T) {
	nested := fmt.Errorf("handler: %w", fmt.Errorf("store: %w", ErrUserNotFound))
	if status, body := render(nested); status != 404 || body["reason"] != "NotFound.UserNotFound" {
		t.Fatalf("两层 %%w 得到 (%d,%s)，want (404,NotFound.UserNotFound)", status, body["reason"])
	}
	lost := fmt.Errorf("query user: %v", ErrUserNotFound)
	if status, body := render(lost); status != 500 || body["reason"] != "InternalError" {
		t.Fatalf("%%v 得到 (%d,%s)，want (500,InternalError)", status, body["reason"])
	}
}
