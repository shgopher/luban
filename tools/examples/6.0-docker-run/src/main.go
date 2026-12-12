// 6.0 的生产版用的最小 Go 服务：够小，但每个端点都对应一条「容器里才看得见」的事。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

var (
	version = "dev" // 构建时用 -ldflags "-X main.version=1.0" 注入，用来演示 tag 回滚
	started = time.Now()
	reqs    atomic.Int64
)

func main() {
	// 默认监听 0.0.0.0；把 BIND 改成 127.0.0.1 就能复现「容器里起来了、宿主连不上」那个坑
	bind := env("BIND", "0.0.0.0")
	port := env("PORT", "8080")
	dataDir := env("DATA_DIR", "/data")

	// /data 是留给数据卷的挂载点：挂卷时它是卷的根，不挂卷时它就是可写层里的一个普通目录
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("建不出 %s：%v", dataDir, err)
	}


	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		host, _ := os.Hostname() // 容器里默认就是容器 ID 的前 12 位
		writeJSON(w, map[string]any{
			"msg":      "hello from container",
			"version":  version,
			"hostname": host,
			"pid":      os.Getpid(), // 容器里通常是 1
			"uptime_s": int(time.Since(started).Seconds()),
			"requests": reqs.Add(1),
		})
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	// /hits：往 DATA_DIR 追加一行再数行数。挂不挂卷，重启后这个数会给出完全不同的答案。
	mux.HandleFunc("/hits", func(w http.ResponseWriter, r *http.Request) {
		f, err := os.OpenFile(dataDir+"/hits.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			http.Error(w, "写不进去："+err.Error(), 500)
			return
		}
		fmt.Fprintf(f, "%s\n", time.Now().Format(time.RFC3339))
		f.Close()
		b, _ := os.ReadFile(dataDir + "/hits.log")
		fmt.Fprintf(w, "hits.log 现在有 %d 行（挂在 %s 上）\n", strings.Count(string(b), "\n"), dataDir)
	})

	// /crash：让进程自己退出，用来复现「容器 Exited(1)、但 docker ps 里看不见」
	mux.HandleFunc("/crash", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "bye")
		log.Printf("收到 /crash，主动退出")
		go func() { time.Sleep(100 * time.Millisecond); os.Exit(1) }()
	})

	// /leak?mb=200：吃内存不还，用来复现 --memory 上限下的 OOMKilled
	mux.HandleFunc("/leak", func(w http.ResponseWriter, r *http.Request) {
		mb := 200
		fmt.Sscanf(r.URL.Query().Get("mb"), "%d", &mb)
		keep := make([][]byte, 0, mb)
		for i := 0; i < mb; i++ {
			b := make([]byte, 1<<20)
			for j := range b {
				b[j] = byte(i)
			}
			keep = append(keep, b)
		}
		fmt.Fprintf(w, "申请了 %d MiB，没释放\n", len(keep))
	})

	log.Printf("listening on %s:%s (version=%s, data=%s)", bind, port, version, dataDir)
	log.Fatal(http.ListenAndServe(bind+":"+port, mux))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
