// 原理版：一个 30 行的「最小 nginx」。
// 它做的正是 nginx 做的两件事：静态请求回文件，/api/ 开头的转给上游。
// 跑法：backend 先起在 127.0.0.1:9001（见 ../backend），
//       ./www 里放一个 index.html，然后 go run main.go
// 对照：每行 Go 代码对应哪条 nginx 指令，见正文原理版一节的对照表。
package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
)

func main() {
	// upstream { server 127.0.0.1:9001; } —— 上游地址
	upstream, _ := url.Parse("http://127.0.0.1:9001")
	proxy := httputil.NewSingleHostReverseProxy(upstream)

	mux := http.NewServeMux()
	// location /api/ { proxy_pass http://backend; } —— 前缀匹配后转发
	mux.Handle("/api/", proxy)
	// root ./www; index index.html; —— 其余请求回静态文件
	mux.Handle("/", http.FileServer(http.Dir("./www")))

	fmt.Println("mini-nginx listening on :8080")
	logFatal(http.ListenAndServe(":8080", mux))
}

func logFatal(err error) {
	if err != nil {
		panic(err)
	}
}
