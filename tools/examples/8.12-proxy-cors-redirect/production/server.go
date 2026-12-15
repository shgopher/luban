package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
)

var (
	role     = flag.String("role", "backend", "backend / proxy")
	listen   = flag.String("listen", "127.0.0.1:38093", "监听地址")
	upstream = flag.String("upstream", "", "代理的上游地址")
	proto    = flag.String("proto", "", "入口终结 TLS 后写入 X-Forwarded-Proto 的值")
)

func proxyHandler(next, clientProto string) http.Handler {
	target, err := url.Parse("http://" + next)
	if err != nil {
		log.Fatal(err)
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	base := rp.Director
	rp.Director = func(r *http.Request) {
		base(r)
		// ReverseProxy 自己在转发前追加 X-Forwarded-For；这里只补入口协议与身份。
		if clientProto != "" {
			r.Header.Set("X-Forwarded-Proto", clientProto)
		}
		r.Header.Set("X-Forwarded-Host", r.Host)
		r.Header.Set("Via", "1.1 "+r.Host)
	}
	return rp
}

func clientFromXFF(raw string, trusted int) string {
	parts := strings.Split(raw, ",")
	if len(parts) <= trusted {
		return "(没有可信任的下一段)"
	}
	return strings.TrimSpace(parts[len(parts)-1-trusted])
}

func modeFrom(r *http.Request) string {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = os.Getenv("CORS_MODE")
	}
	if mode == "" {
		mode = "safe"
	}
	return mode
}

func setCORS(w http.ResponseWriter, mode, origin string) {
	switch mode {
	case "safe":
		if origin == "https://app.example.test" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Token")
			w.Header().Add("Vary", "Origin")
		}
	case "reflect":
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
	case "wildcard":
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
	}
}

func browserDecision(mode, origin string, cred bool) (string, string) {
	if mode == "wildcard" && cred {
		return "拒绝", "Allow-Origin=* 与 Allow-Credentials=true 不能共存"
	}
	if mode == "safe" && origin != "https://app.example.test" {
		return "拒绝", "Origin 不在白名单"
	}
	if mode == "reflect" && origin != "" {
		return "放行", "浏览器放行，但服务端反射任意 Origin：CORS 不是鉴权"
	}
	if mode == "safe" {
		return "放行", "命中白名单，凭证请求可带具体 Origin"
	}
	return "拒绝", "没有可用的 Allow-Origin"
}

func backend() {
	trust := 1
	if raw := os.Getenv("TRUST_HOPS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			trust = n
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/who", func(w http.ResponseWriter, r *http.Request) {
		xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		xfp := r.Header.Get("X-Forwarded-Proto")
		if xfp == "" {
			xfp = "(空)"
		}
		scheme := "http"
		if xfp != "(空)" {
			scheme = xfp
		}
		hop := r.Header.Get("X-Trace-Hop")
		if hop == "" {
			hop = "(空)"
		}
		fmt.Fprintf(w, "path=/who remote=%s raw-xff=[%s] client=%s trust-hops=%d\n", r.RemoteAddr, xff, clientFromXFF(xff, trust), trust)
		fmt.Fprintf(w, "path=/who host=%s xfp=%s via=%s hop-header=%s self-url=%s://%s/who\n", r.Host, xfp, r.Header.Get("Via"), hop, scheme, r.Host)
	})
	mux.HandleFunc("/cors", func(w http.ResponseWriter, r *http.Request) {
		mode := modeFrom(r)
		origin := r.Header.Get("Origin")
		setCORS(w, mode, origin)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fmt.Fprintf(w, "path=/cors mode=%s origin=%s\n", mode, origin)
	})
	mux.HandleFunc("/cors-check", func(w http.ResponseWriter, r *http.Request) {
		mode := modeFrom(r)
		origin := r.URL.Query().Get("origin")
		cred := r.URL.Query().Get("cred") == "true"
		decision, reason := browserDecision(mode, origin, cred)
		fmt.Fprintf(w, "path=/cors-check mode=%s origin=%s cred=%t decision=%s reason=%s\n", mode, origin, cred, decision, reason)
	})
	for _, code := range []int{301, 302, 303, 307, 308} {
		code := code
		mux.HandleFunc(fmt.Sprintf("/go-%d", code), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/landed")
			w.WriteHeader(code)
		})
	}
	mux.HandleFunc("/chain", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/step2")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/step2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/landed")
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/landed", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "path=/landed method=%s body=%s\n", r.Method, strings.TrimSpace(string(body)))
	})
	log.Fatal(http.ListenAndServe(*listen, mux))
}

func main() {
	flag.Parse()
	if *role == "proxy" {
		if *upstream == "" {
			log.Fatal("proxy 需要 -upstream")
		}
		log.Fatal(http.ListenAndServe(*listen, proxyHandler(*upstream, *proto)))
	}
	backend()
}
