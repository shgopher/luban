package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// provider 是一个"服务实例"：它对外提供业务接口 /api/pay，并暴露 /healthz 给注册中心探。
// 把 healthz 和业务接口分开，是为了能演示"探针挂了但进程还活着"这种最难判的情况。
type provider struct {
	addr    string // 127.0.0.1:18081，既是监听地址，也是注册到 Consul 的地址
	healthy atomic.Bool
	hits    atomic.Int64
	srv     *http.Server
}

func newProvider(port int) *provider {
	p := &provider{addr: fmt.Sprintf("127.0.0.1:%d", port)}
	p.healthy.Store(true)
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if !p.healthy.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("dependency timeout: mysql 3306"))
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/pay", func(w http.ResponseWriter, r *http.Request) {
		p.hits.Add(1)
		if !p.healthy.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":"db down"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	})
	p.srv = &http.Server{Addr: p.addr, Handler: mux}
	return p
}

func (p *provider) start() error {
	ln, err := net.Listen("tcp", p.addr)
	if err != nil {
		return err
	}
	go p.srv.Serve(ln)
	return nil
}

func (p *provider) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	p.srv.Shutdown(ctx)
}

func (p *provider) setHealthy(v bool) { p.healthy.Store(v) }

// registration 是交给 Consul 的注册体。Check 的地址必须是"注册中心视角"能访问到的地址，
// 所以这里用实例自己的可达地址，而不是在消费端看来"我连得上"的地址。
func (p *provider) registration(id, service string) map[string]any {
	return map[string]any{
		"ID":      id,
		"Name":    service,
		"Address": "127.0.0.1",
		"Port":    portOf(p.addr),
		"Tags":    []string{"v2", "zone-a"},
		"Check": map[string]any{
			"HTTP":                           fmt.Sprintf("http://%s/healthz", p.addr),
			"Interval":                       "5s",
			"Timeout":                        "2s",
			"DeregisterCriticalServiceAfter": "1m",
		},
	}
}

func portOf(addr string) int {
	_, port, _ := net.SplitHostPort(addr)
	var n int
	fmt.Sscanf(port, "%d", &n)
	return n
}

func (p *provider) String() string { return p.addr }
