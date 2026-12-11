// 47.5 生产版的后端：一个成功接口 + 一个永远 503 的接口，用来观察重试放大。
package main

import (
	"log"
	"net/http"
	"time"
)

func main() {
	http.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("hit %s %s", r.Method, r.URL.Path)
		w.Write([]byte("ok from backend\n"))
	})
	http.HandleFunc("/fail", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("hit %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("inventory unavailable\n"))
	})
	http.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("hit %s %s", r.Method, r.URL.Path)
		time.Sleep(1500 * time.Millisecond)
		w.Write([]byte("slow done\n"))
	})
	log.Println("backend listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
