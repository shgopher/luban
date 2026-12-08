// 34.7 演示「客户端缓存这一级到底挡掉了什么」：
// 两种可缓存的东西，两种完全不同的省钱方式。
//
//	/app-8f3a2c.js  → 一年内浏览器不问；问的时候，服务端只回 304，不回 body
//	/api/stock      → 每次都问；但答「没变」，body 还是不发
//
// 跑法：go run ./etag304，另开一个终端执行 ./run.sh 里的 curl。
package main

import (
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
)

// 用计数器把「服务端到底干了几次活」摊在日志里。
var fullResponses, notModified int64

const jsBody = `(function(){console.log("v42 build 8f3a2c")})();`

func main() {
	// ① 带内容哈希的文件名 + 一年 max-age：浏览器在一年内根本不会来问。
	//    ⚠️ 前提是文件名里的哈希会随内容变；没有哈希，用户会卡在旧版本上。
	http.HandleFunc("/app-8f3a2c.js", func(w http.ResponseWriter, r *http.Request) {
		etag := `"8f3a2c"` // 内容变了，这个值必须变
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			atomic.AddInt64(&notModified, 1)
			w.WriteHeader(http.StatusNotModified) // 304：没有 body
			log.Printf("304 /app-8f3a2c.js（省下 %d 字节 body）", len(jsBody))
			return
		}
		atomic.AddInt64(&fullResponses, 1)
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, jsBody)
		log.Printf("200 /app-8f3a2c.js（发出 %d 字节 body）", len(jsBody))
	})

	// ② no-cache 不是「不缓存」，是「可以存，但每次用之前必须来问一句」。
	//    库存这种变一秒就错的数据，就该用这条路：省 body，不省请求。
	http.HandleFunc("/api/stock", func(w http.ResponseWriter, r *http.Request) {
		var stock int64 = 42
		etag := fmt.Sprintf(`"stock-%d"`, stock)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			atomic.AddInt64(&notModified, 1)
			w.WriteHeader(http.StatusNotModified)
			log.Printf("304 /api/stock（校验通过，不传 body）")
			return
		}
		atomic.AddInt64(&fullResponses, 1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"sku":1,"stock":%d}`, stock)
		log.Printf("200 /api/stock（发出 body）")
	})

	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "200 完整响应 %d 次，304 空响应 %d 次\n",
			atomic.LoadInt64(&fullResponses), atomic.LoadInt64(&notModified))
	})

	log.Println("监听 :8080")
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", nil))
}
