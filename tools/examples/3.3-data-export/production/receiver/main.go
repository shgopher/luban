// 沙盘里的「境外接收方」：只把收到的请求体原样打到标准输出，用来证明数据已经越过边界。
package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
)

func main() {
	log.SetFlags(0)
	http.HandleFunc("/ingest", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		log.Printf("RECEIVED path=%s body=%s", r.URL.Path, string(body))
		fmt.Fprint(w, "received\n")
	})
	log.Println("RECEIVER ready :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
