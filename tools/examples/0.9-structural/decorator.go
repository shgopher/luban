package main

import "net/http"

// Middleware 是 Go 里装饰器的标准形态：吃一个 Handler，吐一个 Handler。
type Middleware func(http.Handler) http.Handler

// Chain 把中间件按声明顺序叠起来：Chain(a,b,c) 的执行顺序是 a→b→c→handler。
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- { // 反向包裹，保证第一个最先执行
		h = mws[i](h)
	}
	return h
}

// counter 是一个「有状态」的装饰器：统计请求数。
type counter struct{ n int }

func WithCount(c *counter) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c.n++
			next.ServeHTTP(w, r)
		})
	}
}

// WithNoop 是「什么都不做」的装饰器：用来单独测量一层包装本身的成本。
func WithNoop(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

// okHandler 是链条末端的业务处理器。
var okHandler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rw.WriteHeader(200) })

// Tag 记录进入/离开顺序，用来观察装饰器的顺序依赖。
func Tag(name string, trace *[]string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*trace = append(*trace, name+">")
			next.ServeHTTP(w, r)
			*trace = append(*trace, "<"+name)
		})
	}
}

// nopWriter 是零分配的 ResponseWriter，避免测试桩自身分配污染数字。
type nopWriter struct{}

func (nopWriter) Header() http.Header         { return http.Header{} }
func (nopWriter) Write(p []byte) (int, error) { return len(p), nil }
func (nopWriter) WriteHeader(int)             {}

var req = &http.Request{Method: http.MethodGet, RequestURI: "/x"}
