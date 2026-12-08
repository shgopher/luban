package main

import (
	"fmt"
	"net/http"
)

// Middleware 是 Go 里最标准的一档隔板：http.Handler 进、http.Handler 出。
// 它同时是「装饰器」（职责叠加）和「责任链」（顺序执行）的落地形态。
type Middleware func(http.Handler) http.Handler

// WithTrace 只做一件事：进来打个标记，出去打个标记。
// 用这种方式能把「洋葱顺序」直接打成可见的输出。
func WithTrace(tag string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Println("  进入", tag)
			next.ServeHTTP(w, r)
			fmt.Println("  离开", tag)
		})
	}
}

// Chain 把中间件从外到内叠起来：Chain(h, A, B) 的执行顺序是 A → B → h → B → A。
func Chain(h http.Handler, ms ...Middleware) http.Handler {
	for i := len(ms) - 1; i >= 0; i-- {
		h = ms[i](h)
	}
	return h
}
