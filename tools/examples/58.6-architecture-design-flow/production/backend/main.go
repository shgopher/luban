package main

import (
	"fmt"
	"net/http"
	"os"
	"sync"
)

// 每个后端在内存里记自己见过的 session；换一台后端就不认识这个 cookie，用来演示会话粘住。
var (
	name = os.Getenv("SERVER_NAME")
	mu   sync.Mutex
	sess = map[string]bool{}
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		state := "NEW"
		c, err := r.Cookie("sid")
		if err == nil {
			mu.Lock()
			known := sess[c.Value]
			mu.Unlock()
			if known {
				state = "HIT"
			} else {
				state = "MISS"
			}
		} else {
			sid := fmt.Sprintf("%s-%d", name, len(sess)+1)
			mu.Lock()
			sess[sid] = true
			mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: sid, Path: "/"})
		}
		fmt.Fprintf(w, "server=%s session=%s\n", name, state)
	})
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.ListenAndServe(":8080", nil)
}
