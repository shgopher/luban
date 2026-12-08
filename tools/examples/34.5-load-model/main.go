// 34.5 性能测试与负载模型 的配套演示。
//
// 三部分：
//
//	① 纯算术：一次 500ms 卡顿，被闭环口径的 P99 藏掉了（与机器无关）
//	② 真跑 HTTP：同一个卡顿，闭环发压与开环发压各报什么数
//	③ 阶梯加压：用真实测量找出拐点，再看「QPS 不涨、P99 翻倍」
//
// 全部只用标准库，`go run .` 直接出结果。
package main

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"time"
)

func main() {
	part1C0Arithmetic()
	part2ClosedVsOpen()
	part3KneeSweep()
}

// ─────────────────────────────────────────────────────────────
// ① 纯算术：闭环口径如何吞掉一次卡顿
// ─────────────────────────────────────────────────────────────

const (
	targetRPS = 100
	duration  = 30 * time.Second
	stallFrom = 10 * time.Second
	stallTo   = 10*time.Second + 500*time.Millisecond
	normal    = 2 * time.Millisecond
	stalled   = 500 * time.Millisecond
)

func service(at time.Duration) time.Duration {
	if at >= stallFrom && at < stallTo {
		return stalled // 卡死窗口：落进来的请求都要 500ms
	}
	return normal
}

func part1C0Arithmetic() {
	fmt.Println("① 一次 500ms 卡顿，两种记账口径（目标 100 QPS，跑 30s）")
	fmt.Println()

	interval := time.Second / targetRPS
	var naive, corrected []time.Duration
	now, next := time.Duration(0), time.Duration(0)
	plannedInStall, sentInStall := 0, 0

	// 单线程定速发压：发一个等一个。卡死期间"本该发而未发"的请求不会被记录。
	for next < duration {
		if next >= stallFrom && next < stallTo {
			plannedInStall++
		}
		send := next
		if now > send { // 上一个请求还没返回，发送只能推迟
			send = now
		}
		if send >= stallFrom && send < stallTo {
			sentInStall++
		}
		finish := send + service(send)

		naive = append(naive, finish-send)         // 从"实际发出"算
		corrected = append(corrected, finish-next) // 从"计划发出"算
		now = finish

		next += interval
		if now < next {
			now = next // 空闲时等到下一个时间点
		}
	}

	fmt.Printf("  计划发出 %d 个；卡死窗口 [10s,10.5s) 内计划 %d 个，实际只发出 %d 个\n",
		int(duration/interval), plannedInStall, sentInStall)
	report("  实际发出口径", naive)
	report("  计划发出口径", corrected)
	fmt.Println()
}

func report(name string, xs []time.Duration) {
	s := append([]time.Duration(nil), xs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	over := 0
	var sum time.Duration
	for _, v := range s {
		sum += v
		if v > 100*time.Millisecond {
			over++
		}
	}
	fmt.Printf("%s n=%d avg=%.2fms p50=%v p99=%v max=%v (>100ms: %d)\n",
		name, len(s), float64(sum)/float64(len(s))/float64(time.Millisecond),
		pct(s, 0.50), pct(s, 0.99), s[len(s)-1], over)
}

// pct 用最近秩法：p99 就是"排好序后第 99% 个位置上的值"。
func pct(sorted []time.Duration, q float64) time.Duration {
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// ─────────────────────────────────────────────────────────────
// ② 真跑 HTTP：闭环 vs 开环，同一个服务、同一次卡顿
// ─────────────────────────────────────────────────────────────

const (
	runFor        = 12 * time.Second
	httpStallFrom = 4 * time.Second
	httpStallTo   = 5 * time.Second
	httpService   = 20 * time.Millisecond
	httpStallCost = 1000 * time.Millisecond
	serverWorkers = 32 // 服务端同时处理 32 个 → 容量约 32/20ms = 1600 QPS，远高于下面发的 400 QPS
)

func newStallingServer() (*httptest.Server, time.Time) {
	start := time.Now()
	sem := make(chan struct{}, serverWorkers)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sem <- struct{}{}
		defer func() { <-sem }()

		at := time.Since(start)
		cost := httpService
		if at >= httpStallFrom && at < httpStallTo {
			cost = httpStallCost // 卡顿窗口：每个落进来的请求都多花 1s
		}
		time.Sleep(cost)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return httptest.NewServer(h), start
}

func newClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        2048,
			MaxIdleConnsPerHost: 2048,
			MaxConnsPerHost:     0,
		},
	}
}

func part2ClosedVsOpen() {
	fmt.Printf("② 同一个服务（%d 并发、20ms、第 4s 起卡死 1s），两种发压模型，各跑 12s\n",
		serverWorkers)
	fmt.Println()

	// 闭环：16 个虚拟用户，收到响应才发下一个
	closed := runClosed(8)
	// 开环：固定 400 QPS 到达，不管上一个是否返回
	open := runOpen(400)

	fmt.Println("  闭环 8 个虚拟用户：")
	fmt.Printf("    完成 %d 个，实际速率 %.0f QPS\n", closed.n, closed.qps)
	fmt.Printf("    p50=%s p99=%s max=%s，超时/错误 %d\n",
		ms(closed.p50), ms(closed.p99), ms(closed.max), closed.errors)
	fmt.Println("  开环 400 QPS 定速：")
	fmt.Printf("    计划 %d 个，实际发出 %d 个，完成 %d 个，实际速率 %.0f QPS\n",
		open.planned, open.sent, open.n, open.qps)
	fmt.Printf("    按实际发出计时：p99=%s max=%s\n", ms(open.p99Raw), ms(open.maxRaw))
	fmt.Printf("    按计划发出计时：p99=%s max=%s，超时 %d 个\n", ms(open.p99Cor), ms(open.maxCor), open.timeouts)
	fmt.Println()
	fmt.Println("  两边都远没到容量上限，差别只来自发压模型：")
	fmt.Println("  闭环只有 8 个样本碰上卡顿（占 0.2%，落在 P99 之外）；")
	fmt.Println("  开环把卡顿期间到达的 400 个请求全变成排队样本（占 8%，P99 直接冲到 900ms 以上）。")
	fmt.Println()
}

type closedResult struct {
	n, errors     int
	qps           float64
	p50, p99, max time.Duration
}

func runClosed(users int) closedResult {
	srv, _ := newStallingServer()
	defer srv.Close()
	client := newClient()

	var mu sync.Mutex
	var lat []time.Duration
	var errs int64
	deadline := time.Now().Add(runFor)

	var wg sync.WaitGroup
	for i := 0; i < users; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				start := time.Now()
				resp, err := client.Get(srv.URL)
				if err == nil {
					_, _ = resp.Body.Read(make([]byte, 32))
					resp.Body.Close()
				}
				el := time.Since(start)
				mu.Lock()
				lat = append(lat, el)
				if err != nil {
					errs++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	r := closedResult{n: len(lat), errors: int(errs)}
	r.qps = float64(len(lat)) / runFor.Seconds()
	r.p50 = pct(lat, 0.50)
	r.p99 = pct(lat, 0.99)
	r.max = lat[len(lat)-1]
	return r
}

type openResult struct {
	planned, sent, n, timeouts int
	qps                        float64
	p99Raw, p99Cor             time.Duration
	maxRaw, maxCor             time.Duration
}

func runOpen(rate int) openResult {
	srv, _ := newStallingServer()
	defer srv.Close()
	client := newClient()

	interval := time.Second / time.Duration(rate)
	deadline := time.Now().Add(runFor)
	inflight := make(chan struct{}, 4096)

	var mu sync.Mutex
	var raw, cor []time.Duration
	var planned, sent, timeouts int
	var wg sync.WaitGroup

	next := time.Now()
	for time.Now().Before(deadline) {
		planned++
		// 到点就发：不因为响应慢而推迟（开环的定义）
		inflight <- struct{}{}
		wg.Add(1)
		go func(plannedAt time.Time) {
			defer wg.Done()
			defer func() { <-inflight }()

			mu.Lock()
			sent++
			mu.Unlock()

			start := time.Now()
			resp, err := client.Get(srv.URL)
			if err == nil {
				_, _ = resp.Body.Read(make([]byte, 32))
				resp.Body.Close()
			}
			finished := time.Now()
			mu.Lock()
			raw = append(raw, finished.Sub(start))     // 不排队时看到的"延迟"
			cor = append(cor, finished.Sub(plannedAt)) // 用户真正等的时间
			if err != nil {
				timeouts++
			}
			mu.Unlock()
		}(next)

		next = next.Add(interval)
		if d := time.Until(next); d > 0 {
			time.Sleep(d)
		}
	}
	wg.Wait()

	sort.Slice(raw, func(i, j int) bool { return raw[i] < raw[j] })
	sort.Slice(cor, func(i, j int) bool { return cor[i] < cor[j] })
	return openResult{
		planned: planned, sent: sent, n: len(raw), timeouts: timeouts,
		qps:    float64(len(raw)) / runFor.Seconds(),
		p99Raw: pct(raw, 0.99), p99Cor: pct(cor, 0.99),
		maxRaw: raw[len(raw)-1], maxCor: cor[len(cor)-1],
	}
}

// ─────────────────────────────────────────────────────────────
// ③ 阶梯加压：用真实测量找拐点
// ─────────────────────────────────────────────────────────────

func part3KneeSweep() {
	const (
		svc     = 10 * time.Millisecond
		slots   = 8 // 8 个并发位 → 理论容量 8/10ms = 800 QPS
		perStep = 3 * time.Second
	)
	start := time.Now()
	sem := make(chan struct{}, slots)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sem <- struct{}{}
		defer func() { <-sem }()
		time.Sleep(svc)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	client := newClient()

	fmt.Printf("③ 阶梯加压：服务端 %d 个并发位 × 10ms，理论容量 %d QPS，每档 3s\n",
		slots, slots*1000/10)
	fmt.Println()
	fmt.Printf("  %6s %8s %9s %9s %9s %8s\n", "并发", "QPS", "p50", "p99", "L=QPS×avg", "阶段")

	steps := []int{1, 2, 4, 8, 16, 32, 64}
	var prevQPS float64
	var prevP99 time.Duration
	kneeFound := false
	kneeConc, kneeQPS := 0, 0.0
	for i, c := range steps {
		res := runClosedFor(client, srv.URL, c, perStep)
		stage := "线性"
		if i > 0 {
			qpsGrow := (res.qps - prevQPS) / prevQPS
			p99Grow := float64(res.p99-prevP99) / float64(prevP99)
			switch {
			case qpsGrow < 0.10 && p99Grow > 0.50 && !kneeFound:
				stage, kneeFound = "拐点", true
				kneeConc, kneeQPS = c, res.qps
			case qpsGrow < 0.10 && p99Grow <= 0.50 && !kneeFound:
				stage = "接近拐点" // 吞吐已经不涨，延迟还没跳
			case qpsGrow < 0.10:
				stage = "饱和"
			}
		}
		avg := res.avg
		littles := res.qps * avg.Seconds()
		fmt.Printf("  %6d %8.0f %9s %9s %9.1f %8s\n", c, res.qps, ms(res.p50), ms(res.p99), littles, stage)
		prevQPS, prevP99 = res.qps, res.p99
	}
	if kneeFound {
		fmt.Printf("\n  判定：QPS 增幅 <10%% 且 P99 增幅 >50%% → 拐点在 %d 并发、%.0f QPS\n",
			kneeConc, kneeQPS)
		fmt.Printf("  规划容量 = %.0f × 70%% = %.0f QPS（再留峰值系数）\n", kneeQPS, kneeQPS*0.7)
	} else {
		fmt.Println("\n  没找到拐点：并发拉得不够，或 QPS 仍在涨，继续加压。")
	}
	fmt.Printf("  扫描总耗时 %v\n\n", time.Since(start).Round(100*time.Millisecond))
}

type sweepResult struct {
	qps           float64
	p50, p99, avg time.Duration
}

// ms 把时长写成 ms，读数时不用数小数点。
func ms(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond)) }

func runClosedFor(client *http.Client, url string, users int, d time.Duration) sweepResult {
	// 先热身 100ms：把建连、首包的开销排除在统计外
	warmUntil := time.Now().Add(100 * time.Millisecond)
	var ww sync.WaitGroup
	for i := 0; i < users; i++ {
		ww.Add(1)
		go func() {
			defer ww.Done()
			for time.Now().Before(warmUntil) {
				if resp, err := client.Get(url); err == nil {
					resp.Body.Close()
				}
			}
		}()
	}
	ww.Wait()

	deadline := time.Now().Add(d)
	var mu sync.Mutex
	var lat []time.Duration
	var wg sync.WaitGroup
	for i := 0; i < users; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				start := time.Now()
				resp, err := client.Get(url)
				if err == nil {
					resp.Body.Close()
				}
				el := time.Since(start)
				mu.Lock()
				lat = append(lat, el)
				mu.Unlock()
				_ = err
			}
		}()
	}
	wg.Wait()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	var sum time.Duration
	for _, v := range lat {
		sum += v
	}
	return sweepResult{
		qps: float64(len(lat)) / d.Seconds(),
		p50: pct(lat, 0.50), p99: pct(lat, 0.99),
		avg: sum / time.Duration(len(lat)),
	}
}
