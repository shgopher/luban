// 生产演示里的真实 HTTP 后端：把“服务端看到的源地址”和 XFF 原样打印出来。
package main

import (
	"flag"
	"fmt"
	"net/http"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:19080", "监听地址")
	tag := flag.String("tag", "backend", "日志标签")
	flag.Parse()
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		reqtag := r.Header.Get("X-Tag")
		if reqtag == "" {
			reqtag = "-"
		}
		xff := r.Header.Get("X-Forwarded-For")
		if xff == "" {
			xff = "-"
		}
		line := fmt.Sprintf("tag=%s remote=%s xff=%s reqtag=%s", *tag, r.RemoteAddr, xff, reqtag)
		fmt.Println(line)
		fmt.Fprintln(w, line)
	})
	if err := http.ListenAndServe(*listen, nil); err != nil {
		fmt.Println("server error:", err)
	}
}
