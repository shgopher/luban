// 通知网关替身：真正监听端口的 HTTP 服务，不是内存 mock。
// order_id 以 9 结尾返回 500，用来演示「支付已落库、通知失败」这条真实失败路径。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
)

type paidEvent struct {
	OrderID string `json:"order_id"`
	Event   string `json:"event"`
}

func main() {
	addr := flag.String("addr", "127.0.0.1:28081", "监听地址")
	spool := flag.String("spool", "paid-events.log", "成功通知落盘文件")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/paid", func(w http.ResponseWriter, r *http.Request) {
		var ev paidEvent
		if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(ev.OrderID, "9") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":"gateway busy"}`)
			return
		}
		f, err := os.OpenFile(*spool, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			http.Error(w, "spool error", http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(f, "%s:%s\n", ev.OrderID, ev.Event)
		f.Close()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"msgId":"EVT-%s"}`, ev.OrderID)
	})
	if err := http.ListenAndServe(*addr, mux); err != nil {
		panic(err)
	}
}
