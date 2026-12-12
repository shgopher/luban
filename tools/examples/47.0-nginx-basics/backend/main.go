// 后端回显服务：47.0 实验里被 nginx 代理的两台上游。
// 用法：BACKEND_NAME=backend-a BACKEND_PORT=9001 ./backend
// 它只在响应里自报家门（自己是谁、收到什么路径、客户端 Host 是什么），
// 让「请求到底落到了哪台上游」可以肉眼验证。
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	name := os.Getenv("BACKEND_NAME")
	if name == "" {
		name = "unnamed-backend"
	}
	port := os.Getenv("BACKEND_PORT")
	if port == "" {
		port = "9001"
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello from %s, path=%s, Host header=%s\n", name, r.URL.Path, r.Host)
	})

	addr := ":" + port
	log.Printf("%s listening on %s", name, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
