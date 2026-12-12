// 生产版：一个真实 net/http 服务里，常态按类型回 4xx，意外由边界中间件兜成 500 并报警。
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
)

var ErrNotFound = errors.New("order not found")

type ValidationError struct{ Field string }

func (e *ValidationError) Error() string { return "invalid " + e.Field }

// loadOrder 只认三种常态；id=bug 模拟程序自己坏了（意外）。
func loadOrder(id string) (string, error) {
	if id == "" {
		return "", &ValidationError{Field: "id"}
	}
	if id == "bug" {
		panic("db connection is nil")
	}
	if id != "9527" {
		return "", ErrNotFound
	}
	return "order-9527", nil
}

// recoverBoundary 是进程边界：任何漏到这里的 panic 都记一条 ALERT，再回 500。
// 业务 goroutine 的 panic 不会自动回到这里，所以每个自己起的 goroutine 都要有同样的兜底。
func recoverBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("ALERT panic path=%s err=%v", r.URL.Path, rec)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	order, err := loadOrder(id)
	if err != nil {
		var ve *ValidationError
		switch {
		case errors.As(err, &ve):
			http.Error(w, ve.Error(), http.StatusBadRequest) // 用户的错：400
		case errors.Is(err, ErrNotFound):
			http.Error(w, err.Error(), http.StatusNotFound) // 查不到：404
		default:
			panic(err) // 没归类 = 意外，交给边界
		}
		return
	}
	fmt.Fprintln(w, order)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/order", orderHandler)
	addr := "127.0.0.1:18080"
	log.Printf("listening %s", addr)
	if err := http.ListenAndServe(addr, recoverBoundary(mux)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
