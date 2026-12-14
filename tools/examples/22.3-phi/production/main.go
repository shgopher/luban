// 22.3 生产版：真实 net/http 心跳 + φ accrual 判定；一个二进制两种角色。
// 用法：go run . -role=monitor -scenario=normal|stall|down [-dry-run] [-threshold=8]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"time"
)

var (
	role      = flag.String("role", "monitor", "monitor 或 target")
	port      = flag.Int("port", 38123, "心跳端口")
	scenario  = flag.String("scenario", "normal", "normal | stall | down")
	threshold = flag.Float64("threshold", 8, "触发摘流量的 φ 阈值")
	dryRun    = flag.Bool("dry-run", false, "只记录不动作")
	pollMS    = flag.Int("poll-ms", 100, "轮询间隔 ms")
	warmup    = flag.Int("warmup", 10, "预热心跳条数")
	maxMS     = flag.Int("max-ms", 2500, "观察总时长 ms")
)

func upperTail(z float64) float64 { return 0.5 * math.Erfc(z/math.Sqrt2) }

func phi(t, mu, sigma float64) float64 {
	if sigma <= 0 {
		sigma = 0.001
	}
	p := upperTail((t - mu) / sigma)
	if p <= 0 {
		return 30
	}
	return -math.Log10(p)
}

func stats(xs []float64) (float64, float64) {
	var sum, ss float64
	for _, x := range xs {
		sum += x
	}
	mu := sum / float64(len(xs))
	for _, x := range xs {
		ss += (x - mu) * (x - mu)
	}
	return mu, math.Sqrt(ss / float64(len(xs)-1))
}

func serve() {
	n := 0
	jitter := []int64{0, 20, -10, 15, -20, 25, 5, -15, 10, -5}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		n++
		if *scenario == "stall" && n > *warmup {
			time.Sleep(2000 * time.Millisecond) // 模拟一次长停顿
		} else {
			time.Sleep(time.Duration(jitter[(n-1)%len(jitter)]) * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "{\"ok\":true,\"seq\":%d}", n)
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", *port),
		Handler:           mux,
		ReadHeaderTimeout: 200 * time.Millisecond,
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, "target error:", err)
		os.Exit(4)
	}
}

func waitReady(url string) bool {
	c := http.Client{Timeout: 100 * time.Millisecond}
	for i := 0; i < 50; i++ {
		resp, err := c.Get(url)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func fmtCross(m map[float64]time.Duration, th float64) string {
	if d, ok := m[th]; ok {
		return fmt.Sprintf("%.0fms", d.Seconds()*1000)
	}
	return "未达到"
}

func monitor() {
	if *scenario != "normal" && *scenario != "stall" && *scenario != "down" {
		fmt.Fprintln(os.Stderr, "未知场景，只能是 normal / stall / down：", *scenario)
		os.Exit(3)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/healthz", *port)
	if *scenario != "down" {
		cmd := exec.Command(os.Args[0], "-role=target", fmt.Sprintf("-port=%d", *port),
			"-scenario="+*scenario, fmt.Sprintf("-warmup=%d", *warmup))
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "启动 target 失败：", err)
			os.Exit(5)
		}
		defer func() {
			cmd.Process.Kill()
			cmd.Wait()
		}()
		if !waitReady(url) {
			fmt.Fprintln(os.Stderr, "target 未就绪：", url)
			os.Exit(6)
		}
	}

	client := http.Client{Timeout: 60 * time.Millisecond}
	start := time.Now()
	lastOK := start
	seen := 0
	if *scenario != "down" {
		seen = 1 // 上面的 waitReady 已经收到过一条心跳
	}
	var intervals []float64
	cross := map[float64]time.Duration{}
	maxPhi := 0.0
	var mu, sigma float64
	var note string

	for time.Since(start) < time.Duration(*maxMS)*time.Millisecond {
		resp, err := client.Get(url)
		now := time.Now()
		elapsed := float64(now.Sub(lastOK).Microseconds()) / 1000

		if err == nil {
			var body struct {
				OK  bool `json:"ok"`
				Seq int  `json:"seq"`
			}
			decErr := json.NewDecoder(resp.Body).Decode(&body)
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if decErr == nil && body.OK {
				if seen > 0 && len(intervals) < *warmup {
					intervals = append(intervals, elapsed)
				}
				lastOK = now
				seen++
			}
		}

		mu, sigma = float64(*pollMS), float64(*pollMS)*0.2
		note = "（预热不足，用默认值）"
		if len(intervals) >= 2 {
			mu, sigma = stats(intervals)
			note = ""
		}
		p := phi(elapsed, mu, sigma)
		if p > maxPhi {
			maxPhi = p
		}
		if seen >= *warmup || *scenario == "down" {
			for _, th := range []float64{3, 8, 12} {
				if _, ok := cross[th]; !ok && p >= th {
					cross[th] = now.Sub(start)
				}
			}
		}
		time.Sleep(time.Duration(*pollMS) * time.Millisecond)
	}

	fmt.Printf("场景=%s 收到正常心跳=%d 次 样本 n=%d μ=%.1fms σ=%.1fms%s\n",
		*scenario, seen, len(intervals), mu, sigma, note)
	fmt.Printf("最大 φ=%.2f 越过 φ=3/8/12 的时刻=%s/%s/%s\n",
		maxPhi, fmtCross(cross, 3), fmtCross(cross, 8), fmtCross(cross, 12))
	if maxPhi >= *threshold {
		if *dryRun {
			fmt.Printf("DRY-RUN: would quarantine node-A at φ=%.2f（没有真的摘流量）\n", maxPhi)
		} else {
			fmt.Printf("ACTION: quarantine node-A at φ=%.2f\n", maxPhi)
		}
	} else {
		fmt.Printf("OK: 最大 φ=%.2f < 阈值 %.0f，不摘流量\n", maxPhi, *threshold)
	}
}

func main() {
	flag.Parse()
	switch *role {
	case "target":
		serve()
	case "monitor":
		monitor()
	default:
		fmt.Fprintln(os.Stderr, "role 只能是 monitor 或 target：", *role)
		os.Exit(2)
	}
}
