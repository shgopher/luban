// 35.4 故障检测：同一条链路，固定超时与 φ 分别什么时候动手。
//
// 三组输出对应正文三处：
//   ① 手算一遍 φ（把 z、尾概率、φ 的每一步打印出来，和正文表格逐格对齐）
//   ② 固定超时 vs φ：同样的误判率要求，检出时间差多少
//   ③ 误判率是"网络的函数"还是"常量的函数"：同一组阈值换一条链路会怎样
package main

import (
	"fmt"
	"math"
)

// phiDetector 只维护最近若干次心跳间隔，不写死任何超时阈值。
type phiDetector struct {
	window []float64 // 历史到达间隔（秒）
	max    int
	last   float64 // 上次心跳时刻（秒，模拟时钟）
	seen   bool    // 是否已经收到过第一次心跳
}

func newPhi(max int) *phiDetector { return &phiDetector{max: max} }

// Heartbeat 在 t 时刻收到心跳，把本次间隔记入滑动窗口。
func (d *phiDetector) Heartbeat(t float64) {
	if d.seen {
		d.window = append(d.window, t-d.last)
		if len(d.window) > d.max {
			d.window = d.window[1:] // 窗口滑动，让检测器跟得上网络变化
		}
	}
	d.last = t
	d.seen = true
}

// stats 返回样本均值与样本标准差（n-1，避免小样本低估抖动）。
func (d *phiDetector) stats() (mean, std float64) {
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

func (d *phiDetector) Mean() float64 { m, _ := d.stats(); return m }
func (d *phiDetector) Std() float64  { _, s := d.stats(); return s }

// tail 是标准正态的右尾概率 Q(z) = P(Z > z) = 1 - Φ(z)。
// 用 erfc 算而不是 1-Φ(z)，是因为 z 大时 Φ(z) 会舍入成 1，尾巴直接丢掉。
func tail(z float64) float64 { return 0.5 * math.Erfc(z/math.Sqrt2) }

// phiAt 给定"距上次心跳已等待 t 秒"算怀疑度。
// φ = -log10(P(间隔 > t | 节点正常))
func phiAt(mean, std, t float64) float64 {
	if std <= 0 {
		return 0
	}
	p := tail((t - mean) / std)
	if p <= 1e-16 {
		return 16 // 用上限代替 +Inf，方便与阈值比较
	}
	return -math.Log10(p)
}

// Phi 是 detector 版本，语义同上。
func (d *phiDetector) Phi(now float64) float64 {
	mean, std := d.stats()
	return phiAt(mean, std, now-d.last)
}

// timeToPhi 反解「距上次心跳多久，φ 才到 target」。
// φ 对 t 单调，二分即可；步长扫描只能给到 0.01s，二分能给出精确值。
func (d *phiDetector) timeToPhi(target float64) float64 {
	mean, std := d.stats()
	if std <= 0 {
		return -1
	}
	lo, hi := 0.0, 1e4
	for i := 0; i < 200; i++ {
		mid := (lo + hi) / 2
		if phiAt(mean, std, mid) < target {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

func feed(gaps []float64) *phiDetector {
	d := newPhi(20)
	t := 0.0
	d.Heartbeat(t) // 先建立一个时间基准，否则第一个间隔会被丢掉
	for _, g := range gaps {
		t += g
		d.Heartbeat(t)
	}
	return d
}

// 两条链路的平均心跳间隔都是 1s，唯一区别是抖动大小。
var (
	calm  = []float64{1.15, 0.85, 1.10, 0.90, 1.20, 0.80, 1.05, 0.95, 1.10, 0.90}
	noisy = []float64{1.50, 0.50, 1.45, 0.55, 1.60, 0.40, 1.35, 0.65, 1.55, 0.45}
)

func main() {
	// ① 手算一遍：把正文那张表的每一格都打印出来。
	d := feed(calm)
	mean, std := d.stats()
	fmt.Println("== ① 手算一遍 φ（抖动小的链路，沉默 1.5s）==")
	fmt.Printf("μ = %.3fs，σ = %.3fs（n=%d，样本标准差用 n-1）\n", mean, std, len(d.window))
	wait := 1.5
	fmt.Printf("已等待 t = %.1fs\n", wait)
	z := (wait - mean) / std
	fmt.Printf("z = (t - μ) / σ = (%.1f - %.3f) / %.3f = %.2f\n", wait, mean, std, z)
	p := tail(z)
	fmt.Printf("P(间隔 > t) = Q(%.2f) = %.2e\n", z, p)
	fmt.Printf("φ = -log10(%.2e) = %.2f\n\n", p, -math.Log10(p))

	// ② 同一条链路：固定超时到点就动手，φ 到阈值才动手。
	fmt.Println("== ② φ=3 与固定超时 3s：谁先动手 ==")
	fmt.Printf("%-8s %-8s %-8s %-14s %-14s\n", "链路", "均值", "标准差", "φ=3 触发", "固定 3s 触发")
	for _, c := range []struct {
		name string
		d    *phiDetector
	}{{"抖动小", feed(calm)}, {"抖动大", feed(noisy)}} {
		fmt.Printf("%-8s %-8.3f %-8.3f %-14.2f %-14.2f\n",
			c.name, c.d.Mean(), c.d.Std(), c.d.timeToPhi(3), 3.0)
	}

	// ③ 误判率：同一个 3s 超时，换一条链路会静默变差；φ 不会。
	fmt.Println("\n== ③ 误判率：固定超时是网络的函数，φ 是常量的函数 ==")
	fmt.Printf("%-8s %-14s %-14s %-10s %-10s %-10s\n",
		"链路", "固定3s: P", "固定3s: 次/小时", "φ=3: P", "φ=3: 次/小时", "φ=3 检出")
	fmtP := func(p float64) string {
		if p < 1e-12 {
			return "<1e-12"
		}
		return fmt.Sprintf("%.2e", p)
	}
	fmtRate := func(p float64) string {
		if p*3600 < 1e-9 {
			return "<1e-9"
		}
		return fmt.Sprintf("%.2f", p*3600)
	}
	for _, c := range []struct {
		name string
		d    *phiDetector
	}{{"抖动小", feed(calm)}, {"抖动大", feed(noisy)}} {
		z := (3.0 - c.d.Mean()) / c.d.Std()
		pFixed := tail(z)
		fmt.Printf("%-8s %-14s %-14s %-10.0e %-10.2f %-10.2f\n",
			c.name, fmtP(pFixed), fmtRate(pFixed), 1e-3, 1e-3*3600, c.d.timeToPhi(3))
	}
	fmt.Println("\n同一条 3s 超时线：抖动小的链路几乎不误伤，抖动大的链路每小时误伤 0.25 次。")
	fmt.Println("φ=3 反过来：误判率恒定 1e-3（每小时 3.6 次），检出时间从 1.42s 漂到 2.62s。")

	// ④ 分级：动作越重，等得越久。
	fmt.Println("\n== ④ 分级阈值：动作越重，等得越久 ==")
	fmt.Printf("%-6s %-12s %-12s %-14s %-24s\n", "φ", "抖动小(s)", "抖动大(s)", "名义误判/小时", "这个量级能做什么")
	acts := map[float64]string{
		1:  "只够记录、人工排查",
		3:  "告警、进观察名单",
		8:  "摘流量、摘连接",
		12: "切主候选（还要 fencing）",
	}
	for _, target := range []float64{1, 3, 8, 12} {
		fmt.Printf("%-6.0f %-12.2f %-12.2f %-14.4g %-24s\n",
			target,
			feed(calm).timeToPhi(target),
			feed(noisy).timeToPhi(target),
			math.Pow(10, -target)*3600,
			acts[target])
	}
}
