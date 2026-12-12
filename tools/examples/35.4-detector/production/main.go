// 35.4 生产版：把原理版的 φ 算法接到 HTTP 探针上。
//
// 端点分工：
//
//	/livez  —— 只回答「进程本身还活着吗」，失败由 K8s liveness 重启容器；
//	/readyz —— 回答「现在能接新请求吗」，φ 到 3 或依赖注入失败时 503；
//	/phi    —— 输出当前怀疑度，便于把「检测」和「动作」分开观察。
//
// 启动参数全走环境变量，方便在容器里注入失败而不改代码：
//
//	LIVE_FAIL=1      liveness 固定 500；
//	READY_FAIL=1     readiness 固定 503（模拟 DB 依赖挂掉）；
//	STALL_MS=1200    第一次心跳晚到 1200ms（模拟一次 GC 停顿）；
//	PORT=18054       监听端口。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

type detector struct {
	mu      sync.Mutex
	window  []float64 // 最近若干次心跳间隔（秒）
	last    time.Time
	seen    bool
	maxSize int
}

func newDetector() *detector {
	// 用原理版同一组「平稳链路」间隔做历史窗口：均值 1.000s、样本标准差 0.137s。
	gaps := []float64{1.15, 0.85, 1.10, 0.90, 1.20, 0.80, 1.05, 0.95, 1.10, 0.90}
	d := &detector{maxSize: 20}
	now := time.Now()
	t := now
	for _, g := range gaps {
		t = t.Add(-time.Duration(g * float64(time.Second)))
	}
	d.add(t) // 先立一个时间基准，否则第一个间隔会被丢掉
	for _, g := range gaps {
		t = t.Add(time.Duration(g * float64(time.Second)))
		d.add(t)
	}
	d.last = now
	return d
}

func (d *detector) add(t time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.seen {
		d.window = append(d.window, t.Sub(d.last).Seconds())
		if len(d.window) > d.maxSize {
			d.window = d.window[1:]
		}
	}
	d.last = t
	d.seen = true
}

func (d *detector) stats() (mean, std float64) {
	if len(d.window) < 2 {
		return 0, 0
	}
	for _, v := range d.window {
		mean += v
	}
	mean /= float64(len(d.window))
	for _, v := range d.window {
		std += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(std / float64(len(d.window)-1))
}

// phiAt 与原理版逐字同构：φ = -log10(正态右尾概率)。
func phiAt(mean, std, wait float64) float64 {
	if std <= 0 {
		return 0
	}
	p := 0.5 * math.Erfc(((wait-mean)/std)/math.Sqrt2)
	if p <= 1e-16 {
		return 16
	}
	return -math.Log10(p)
}

type phiView struct {
	Phi  float64 `json:"phi"`
	Wait float64 `json:"wait_s"`
	Mean float64 `json:"mean_s"`
	Std  float64 `json:"std_s"`
}

func (d *detector) view(now time.Time) phiView {
	d.mu.Lock()
	wait := now.Sub(d.last).Seconds()
	mean, std := d.stats() // stats 只读 window，仍在同一把锁内
	d.mu.Unlock()
	return phiView{Phi: phiAt(mean, std, wait), Wait: wait, Mean: mean, Std: std}
}

func envInt(name string, def int) int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func main() {
	port := envInt("PORT", 18054)
	interval := time.Duration(envInt("HEARTBEAT_INTERVAL_MS", 1000)) * time.Millisecond
	stall := time.Duration(envInt("STALL_MS", 0)) * time.Millisecond
	d := newDetector()

	go func() {
		first := true
		for {
			wait := interval
			if first && stall > 0 {
				wait += stall
			}
			first = false
			time.Sleep(wait)
			d.add(time.Now())
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("LIVE_FAIL") == "1" {
			http.Error(w, "live down (injected)", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "live ok")
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("READY_FAIL") == "1" {
			http.Error(w, "ready down (dependency injected)", http.StatusServiceUnavailable)
			return
		}
		v := d.view(time.Now())
		if v.Phi >= 3 {
			http.Error(w, fmt.Sprintf("ready down (phi=%.2f)", v.Phi), http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, "ready ok")
	})
	mux.HandleFunc("/phi", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(d.view(time.Now()))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "GET /livez | /readyz | /phi\n")
	})

	addr := fmt.Sprintf(":%d", port)
	log.Printf("probe listening on %s (interval=%s stall=%s)", addr, interval, stall)
	log.Fatal(http.ListenAndServe(addr, mux))
}
