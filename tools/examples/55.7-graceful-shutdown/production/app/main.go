// 生产版被发布的 Go 服务：真实 net/http，按环境变量决定优雅停机参数。
//   INSTANCE=old|new      实例名，写进响应和日志
//   GRACE_WAIT=3s         收到 SIGTERM 后继续服务多久（等价于 preStop sleep / 等摘除 D）
//   DRAIN_TIMEOUT=5s      排空在途请求的上限（Shutdown 的 ctx 超时）
//   NAIVE=1               反例：收到 SIGTERM 立刻 Close（关 listener 和活跃连接）
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

func envDur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func main() {
	inst := os.Getenv("INSTANCE")
	if inst == "" {
		inst = "app"
	}
	graceWait := envDur("GRACE_WAIT", 0)
	drainTimeout := envDur("DRAIN_TIMEOUT", 5*time.Second)
	naive := os.Getenv("NAIVE") == "1"
	start := time.Now()
	logf := func(format string, args ...any) {
		fmt.Printf("[%s t=%5.2fs] %s\n", inst, time.Since(start).Seconds(), fmt.Sprintf(format, args...))
	}

	var inflight atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		inflight.Add(1)
		defer inflight.Add(-1)
		ms, _ := strconv.Atoi(r.URL.Query().Get("ms"))
		if ms > 0 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		fmt.Fprintf(w, "instance=%s inflight=%d\n", inst, inflight.Load())
	})

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()
	logf("listening :8080 (GRACE_WAIT=%s DRAIN_TIMEOUT=%s NAIVE=%v)", graceWait, drainTimeout, naive)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh
	logf("收到 SIGTERM；在途=%d", inflight.Load())

	if naive {
		srv.Close() // 立刻关 listener 和活跃连接，等同 os.Exit(0)
		logf("立即退出（反例：不等摘除、不排空）")
		return
	}

	if graceWait > 0 {
		logf("① 等摘除：继续服务 %s（D 窗口内流量还会进来）", graceWait)
		time.Sleep(graceWait)
	}
	logf("② 停收新连接；③ 排空在途（上限 %s，当前在途=%d）", drainTimeout, inflight.Load())
	ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logf("排空超时：%v（在途=%d 被截断）", err, inflight.Load())
		os.Exit(1) // Shutdown 超时不会强关连接，进程退出时连接被切断
	}
	logf("排空完成（在途=0）；④ 关资源（示例无 DB，连接池关闭点放这里）；退出码 0")
}
