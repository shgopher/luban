// PaaS 视角的部署单元：一个带健康检查的常驻 Web 进程。
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("UNHEALTHY") == "1" {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, "unhealthy")
			return
		}
		fmt.Fprint(w, "ok")
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "app=ok\n")
	})
	http.HandleFunc("/crash", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "crashing\n")
		go func() { os.Exit(1) }() // 模拟进程自己崩，不是外部 stop/kill
	})
	if err := http.ListenAndServe(":8080", nil); err != nil {
		fmt.Fprintln(os.Stderr, "listen failed:", err)
		os.Exit(1)
	}
}
