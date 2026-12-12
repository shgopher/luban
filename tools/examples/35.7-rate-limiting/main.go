package main

import (
	"fmt"
	"math"
	"sort"
)

type limiter interface{ Allow(now int64) bool }

// ① 固定窗口：最省内存，但窗口边界处能放过接近两倍的流量
type fixedWindow struct {
	limit int
	win   int64
	count int
}

func (f *fixedWindow) Allow(now int64) bool {
	if w := now / 1000; w != f.win {
		f.win, f.count = w, 0
	}
	if f.count >= f.limit {
		return false
	}
	f.count++
	return true
}

// ② 滑动窗口计数：用「上一窗口按比例折算 + 当前窗口」近似真实滑动窗口
type slidingCounter struct {
	limit     int
	win       int64
	cur, prev int
}

func (s *slidingCounter) Allow(now int64) bool {
	w := now / 1000
	if w != s.win {
		if w > s.win+1 {
			s.prev = 0 // 中间整秒没有请求，旧窗口早已过期
		} else {
			s.prev = s.cur
		}
		s.cur, s.win = 0, w
	}
	elapsed := float64(now%1000) / 1000
	weighted := float64(s.prev)*(1-elapsed) + float64(s.cur)
	if weighted >= float64(s.limit) {
		return false
	}
	s.cur++
	return true
}

// ③ 令牌桶：桶容量决定能放过多大的突发，速率决定长期平均
type tokenBucket struct {
	rate, burst, tokens float64
	last                int64
}

func newTokenBucket(rate, burst float64) *tokenBucket {
	return &tokenBucket{rate: rate, burst: burst, tokens: burst}
}

func (b *tokenBucket) Allow(now int64) bool {
	b.tokens = math.Min(b.burst, b.tokens+float64(now-b.last)/1000*b.rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

// trace 造 3 秒的到达序列：50 QPS 稳态 + 两个各 100 个的突发，
// 两个突发恰好骑在 1s 窗口边界（900–999ms 与 1000–1099ms）上。
func trace() []int64 {
	var ts []int64
	for ms := int64(0); ms < 3000; ms += 20 {
		ts = append(ts, ms) // 50 QPS
	}
	for i := int64(0); i < 100; i++ {
		ts = append(ts, 900+i)
		ts = append(ts, 1000+i)
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
	return ts
}

// maxIn 返回通过时间戳里任意 width 毫秒窗口内的最大通过数
func maxIn(accepted []int64, width int64) int {
	best, left := 0, 0
	for right := range accepted {
		for accepted[right]-accepted[left] >= width {
			left++
		}
		if right-left+1 > best {
			best = right - left + 1
		}
	}
	return best
}

func run(name string, l limiter, ts []int64) {
	var ok []int64
	for _, t := range ts {
		if l.Allow(t) {
			ok = append(ok, t)
		}
	}
	fmt.Printf("%-22s 通过 %4d  拒绝 %4d  100ms 峰值 %4d  1s 峰值 %4d\n",
		name, len(ok), len(ts)-len(ok), maxIn(ok, 100), maxIn(ok, 1000))
}

func main() {
	ts := trace()
	fmt.Printf("负载：%d 个请求 / 3s，含两个骑在窗口边界上的 100 请求突发；限额 100 QPS\n\n", len(ts))
	run("固定窗口 100/s", &fixedWindow{limit: 100}, ts)
	run("滑动窗口计数 100/s", &slidingCounter{limit: 100}, ts)
	run("令牌桶 rate=100 burst=100", newTokenBucket(100, 100), ts)
	run("令牌桶 rate=100 burst=10", newTokenBucket(100, 10), ts)

	// ④ 自适应：不知道下游容量，只看延迟反馈，用 AIMD 调限额
	fmt.Println("\n自适应限额（下游真实容量 250 QPS，SLO 20ms，需求 450 QPS）")
	limit := 50.0
	var hist []float64
	for step := 0; step < 30; step++ { // 每 200ms 调整一次，共 6s
		offered := math.Min(450, limit)
		lat := 4.0
		if offered > 250 {
			lat = 4 + (offered-250)*0.4 // 超过容量后延迟随超额线性上升
		}
		hist = append(hist, limit)
		if step%5 == 0 {
			verdict := "↑ 放宽 (+10)"
			if lat > 20 {
				verdict = "↓ 收紧 (×0.8)"
			}
			fmt.Printf("    t=%4dms 限额 %5.1f  实测延迟 %5.1fms  %s\n", step*200, limit, lat, verdict)
		}
		if lat > 20 {
			limit *= 0.8 // 乘法下降：过载时快速回撤
		} else {
			limit += 10 // 加法上升：空闲时缓慢试探
		}
	}
	min, max, sum := hist[20], hist[20], 0.0
	for _, v := range hist[20:] {
		min, max, sum = math.Min(min, v), math.Max(max, v), sum+v
	}
	fmt.Printf("    稳态后限额在 %.0f–%.0f 之间锯齿，均值 %.0f QPS\n", min, max, sum/float64(len(hist[20:])))
}
