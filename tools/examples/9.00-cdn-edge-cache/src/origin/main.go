// cdn-origin —— 9.00 节的源站：静态文件 + Cache-Control 头 + 一个动态时间端点
// 用途：给 nginx proxy_cache 当回源源站，验证「命中就不回源、过期才回源」
package main

import (
	"flag"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "监听地址")
	root := flag.String("root", "/var/www/origin", "静态文件根目录")
	ttl := flag.Int("ttl", 10, "Cache-Control max-age 秒数（演示用短 TTL）")
	flag.Parse()

	fs := http.FileServer(http.Dir(*root))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/no-store/") {
			// 失败路径 3：源站说不许存，边缘必须绕过缓存
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "max-age="+strconv.Itoa(*ttl))
		}
		if r.URL.Path == "/time" {
			// 动态端点：每次回源都拿到新时间，用来观察「固化旧值」
			w.Write([]byte(time.Now().Format("15:04:05.000") + "\n"))
			return
		}
		fs.ServeHTTP(w, r)
	})
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.Printf("origin listening on %s root=%s ttl=%ds", *addr, *root, *ttl)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
