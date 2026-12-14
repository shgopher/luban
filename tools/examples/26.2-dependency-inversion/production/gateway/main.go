// 短信网关替身：一个真正监听端口的 HTTP 服务，不是内存 mock。
// 手机号以 9 结尾返回 500，用来演示「短信失败」这条真实失败路径。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
)

type smsRequest struct {
	Phone string `json:"phone"`
	Msg   string `json:"msg"`
}

func main() {
	addr := flag.String("addr", "127.0.0.1:28080", "监听地址")
	spool := flag.String("spool", "sms-spool.log", "成功投递的短信落盘文件")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/sms", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req smsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(req.Phone, "9") {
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
		fmt.Fprintf(f, "%s:%s\n", req.Phone, req.Msg)
		f.Close()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"msgId":"SMS-%s"}`, req.Phone)
	})
	mux.HandleFunc("/spool", func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(*spool)
		if err != nil {
			http.Error(w, "empty", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(b)
	})

	fmt.Printf("gateway listening on %s\n", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
