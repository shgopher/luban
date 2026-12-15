package main

import (
	"flag"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

var (
	mu      sync.Mutex
	version = "v1"
	failing bool
	pulls   int
)

func setVersion(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	if v := r.URL.Query().Get("set"); v != "" {
		version = v
	}
	fmt.Fprintf(w, "version=%s failing=%t\n", version, failing)
}

func setFail(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	failing = r.URL.Query().Get("on") == "1"
	fmt.Fprintf(w, "failing=%t\n", failing)
}

func count(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Fprintf(w, "origin_pulls=%d version=%s failing=%t\n", pulls, version, failing)
}

func asset(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	fail := failing
	pulls++
	n := pulls
	v := version
	mu.Unlock()
	fmt.Printf("ORIGIN %s %s #%d\n", r.URL.Path, v, n)
	if fail {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, "origin-503\n")
		return
	}
	if r.URL.Path != "/static/app.js" && strings.HasPrefix(r.URL.Path, "/static/app.") && strings.HasSuffix(r.URL.Path, ".js") {
		hash := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/static/app."), ".js")
		fmt.Fprintf(w, "body=%s\n", hash)
		return
	}
	fmt.Fprintf(w, "body=%s\n", v)
}

func index(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	v := version
	mu.Unlock()
	hash := "cafebabe"
	if v == "v2" {
		hash = "9f2c"
	}
	fmt.Fprintf(w, "<html><script src=\"/static/app.%s.js\"></script></html>\n", hash)
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/", index)
	mux.HandleFunc("/static/", asset)
	mux.HandleFunc("/admin/count", count)
	mux.HandleFunc("/admin/fail", setFail)
	mux.HandleFunc("/admin/version", setVersion)
	fmt.Println("ORIGIN_READY", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		panic(err)
	}
}
