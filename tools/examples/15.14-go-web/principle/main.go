package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"
)

type msg struct {
	Message string `json:"message"`
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", "req-1")
		next.ServeHTTP(w, r)
	})
}

func hello(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Millisecond)
	defer cancel()
	select {
	case <-ctx.Done():
		http.Error(w, "timeout", http.StatusGatewayTimeout)
		return
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(msg{Message: "hello " + r.URL.Query().Get("name")})
	}
}

func slow(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Millisecond)
	defer cancel()
	select {
	case <-time.After(30 * time.Millisecond):
		_, _ = w.Write([]byte("done"))
	case <-ctx.Done():
		http.Error(w, "timeout", http.StatusGatewayTimeout)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", hello)
	mux.HandleFunc("GET /slow", slow)
	srv := httptest.NewServer(withRequestID(mux))
	defer srv.Close()
	for _, path := range []string{"/hello?name=go", "/slow"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			panic(err)
		}
		buf := make([]byte, 128)
		n, _ := resp.Body.Read(buf)
		resp.Body.Close()
		fmt.Printf("%s -> %d %s%s\n", path, resp.StatusCode, string(buf[:n]), resp.Header.Get("X-Request-ID"))
	}
}
