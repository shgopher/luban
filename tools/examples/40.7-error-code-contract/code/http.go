package main

import (
	"encoding/json"
	"net/http"
)

// writeError 是边界唯一写 HTTP 错误响应的地方。
// 状态码在 WriteHeader 那一刻锁定，后面再改不了；所以「渲染一次」不是纪律口号，
// 而是 net/http 的硬约束。
func writeError(w http.ResponseWriter, err error) {
	e := FromError(err)
	if e == nil {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(e.Code)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"reason":  e.Reason,
		"message": e.Message,
	})
}

// handler 是生产版入口：业务失败时走上方的统一出口，成功时只写 200。
func handler(getUser func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := getUser(); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "alice"})
	}
}
