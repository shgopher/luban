package main

import (
	"fmt"
	"net/http"
	"strings"
)

func main() {
	http.HandleFunc("/__ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "pong\n")
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 源文件按 v 区分，模拟版本化发布的 app.v1.js / app.v2.js。
		v := r.URL.Query().Get("v")
		if v == "" {
			v = "1"
		}
		// 源站按客户端声明的压缩能力返回不同字节流。
		enc := "identity"
		if strings.Contains(r.Header.Get("Accept-Encoding"), "br") {
			enc = "br"
		} else if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			enc = "gzip"
		}
		w.Header().Set("Cache-Control", "public, max-age=600")
		fmt.Fprintf(w, "body=v%s enc=%s\n", v, enc)
	})

	http.HandleFunc("/private/", func(w http.ResponseWriter, r *http.Request) {
		// 因人而异的响应：禁止进公共缓存。
		w.Header().Set("Cache-Control", "private, no-store")
		fmt.Fprintf(w, "user=%s\n", r.Header.Get("X-User"))
	})

	if err := http.ListenAndServe(":8082", nil); err != nil {
		panic(err)
	}
}
