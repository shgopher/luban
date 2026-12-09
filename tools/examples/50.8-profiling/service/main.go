// 50.8 生产版：Grafana Pyroscope 持续剖析的接入程序。
//
// 一个结算服务，带三个开关：
//   - /admin/hot?on=1   打开“回归版”热点（模拟一次发布引入的劣化）
//   - /admin/wait?ms=N  让下游调用变成阻塞等待（制造“CPU 不高但很慢”）
//   - PROFILE_ENABLED=false  关掉 SDK（可退）
//
// 版本标签来自 VERSION 环境变量，这是“发布前后 diff”的前提。
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/grafana/pyroscope-go"
)

var (
	hotOn   atomic.Bool
	waitMS  atomic.Int64
	reqs    atomic.Int64
	slowest atomic.Int64
	mu      sync.Mutex // 被 block/mutex profile 观测的锁
)

// 造一个真正的 CPU 热点：对小对象做 SHA-256，循环次数可调。
func checksum(payload []byte) [32]byte {
	sum := sha256.Sum256(payload)
	return sum
}

// risky: 回归版才走的分支，做“每请求编译正则 + 反复切分”，是常见的性能劣化写法。
func risky(body string) int {
	parts := strings.Split(body, ",")
	n := 0
	for _, p := range parts {
		// 每次调用都重新解析一遍规则，真实项目里常见于“规则热更新”写错位置
		r := strings.NewReplacer("a", "b", "c", "d")
		n += len(r.Replace(p))
	}
	return n
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqs.Add(1)

	body := strings.Repeat("a,b,c,d,e,f,g,", 200) + strconv.FormatInt(start.UnixNano(), 10)
	var acc [32]byte
	for i := 0; i < 200; i++ {
		acc = checksum([]byte(body))
	}
	if hotOn.Load() {
		_ = risky(body)
	}

	// 下游等待：不是 CPU，是阻塞；只有 block/mutex/off-CPU 类数据看得见
	if ms := waitMS.Load(); ms > 0 {
		done := make(chan struct{})
		go func() { time.Sleep(time.Duration(ms) * time.Millisecond); close(done) }()
		<-done
		mu.Lock()
		mu.Unlock()
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":  true,
		"sum": fmt.Sprintf("%x", acc[:4]),
	})

	el := time.Since(start).Milliseconds()
	for {
		old := slowest.Load()
		if el <= old || slowest.CompareAndSwap(old, el) {
			break
		}
	}
}

func main() {
	// HOT=1：模拟“这次发布引入了一个热点”，用于演示版本差分
	hotOn.Store(os.Getenv("HOT") == "1")

	version := os.Getenv("VERSION")
	if version == "" {
		version = "dev"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:9500"
	}

	// 生产上必须显式打开 block/mutex 采样，否则这两类 profile 永远是空的。
	// BLOCK_RATE=0 用来复现“默认关着，等待型问题采集为空”的坑。
	if rate := envInt("BLOCK_RATE", 1); rate > 0 {
		runtime.SetBlockProfileRate(rate)
		log.Printf("block profile rate = %d", rate)
	} else {
		log.Printf("block profile disabled (BLOCK_RATE=0)")
	}
	if frac := envInt("MUTEX_FRACTION", 5); frac > 0 {
		runtime.SetMutexProfileFraction(frac)
		log.Printf("mutex profile fraction = %d", frac)
	} else {
		log.Printf("mutex profile disabled (MUTEX_FRACTION=0)")
	}

	// 可退开关：PROFILE_ENABLED=false 直接不启动采集，进程照常服务
	if os.Getenv("PROFILE_ENABLED") != "false" {
		prof, err := pyroscope.Start(pyroscope.Config{
			ApplicationName: "checkout",
			ServerAddress:   env("PYROSCOPE_ADDR", "http://127.0.0.1:4040"),
			Logger:          pyroscope.StandardLogger,
			Tags: map[string]string{
				"version": version,
				"pod":     env("POD", "checkout-0"),
				"region":  env("REGION", "cn-hangzhou"),
			},
			ProfileTypes: []pyroscope.ProfileType{
				pyroscope.ProfileCPU,
				pyroscope.ProfileAllocSpace,
				pyroscope.ProfileInuseSpace,
				pyroscope.ProfileGoroutines,
				pyroscope.ProfileBlockDuration, // 阻塞时长：等待型问题的证据
				pyroscope.ProfileMutexDuration,
			},
		})
		if err != nil {
			// SDK 起不来不等于服务不能干活：记日志、继续服务
			log.Printf("pyroscope start failed: %v", err)
		} else {
			defer prof.Stop()
			log.Printf("pyroscope started: version=%s server=%s", version, env("PYROSCOPE_ADDR", "http://127.0.0.1:4040"))
		}
	} else {
		log.Printf("pyroscope disabled by PROFILE_ENABLED=false")
	}

	http.HandleFunc("/order", orderHandler)
	http.HandleFunc("/admin/hot", func(w http.ResponseWriter, r *http.Request) {
		hotOn.Store(r.URL.Query().Get("on") == "1")
		fmt.Fprintf(w, "hot=%v\n", hotOn.Load())
	})
	http.HandleFunc("/admin/wait", func(w http.ResponseWriter, r *http.Request) {
		ms, _ := strconv.Atoi(r.URL.Query().Get("ms"))
		waitMS.Store(int64(ms))
		fmt.Fprintf(w, "wait_ms=%d\n", ms)
	})
	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		var ru syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
		cpuSeconds := float64(ru.Utime.Sec+ru.Stime.Sec) + float64(ru.Utime.Usec+ru.Stime.Usec)/1e6
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version":    version,
			"reqs":       reqs.Load(),
			"cpu_s":      cpuSeconds, // 进程累计 CPU 时间，用来算每个请求的 CPU 成本
			"slowest_ms": slowest.Load(),
			"goroutines": runtime.NumGoroutine(),
			"hot":        hotOn.Load(),
			"wait_ms":    waitMS.Load(),
		})
	})
	log.Printf("checkout %s listening on %s", version, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
