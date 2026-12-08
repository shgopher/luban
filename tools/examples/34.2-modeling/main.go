// 34.2 性能建模的配套演示：把正文里每一次手算都跑一遍。
//
// 前四组是确定性算术（任何机器重跑都一样）；
// 第五组是 M/M/c 的蒙特卡洛模拟，用固定种子，结果只随样本量小幅波动。
package main

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// ---------- ① 四条运算律 ----------

func bottleneck() {
	const qps, apiS, apiC = 300.0, 0.008, 4.0
	const dbV, dbS, dbC = 4.0, 0.004, 8.0

	fmt.Println("① 四条运算律：先算每个资源的利用率 U，最高的那个先饱和")
	fmt.Printf("   300 QPS: API U = %.1f%%，DB U = %.1f%%\n",
		qps*apiS/apiC*100, qps*dbV*dbS/dbC*100)
	fmt.Printf("   350 QPS: API U = %.1f%%，DB U = %.1f%%\n",
		350*apiS/apiC*100, 350*dbV*dbS/dbC*100)
	fmt.Printf("   350 QPS 且 DB 访问 5 次: DB U = %.1f%%  ← 先撞线\n",
		350*5*dbS/dbC*100)
	fmt.Printf("   350 QPS 且 API 优化到 6ms: API U = %.1f%%，DB 仍是 %.1f%%\n\n",
		350*0.006/apiC*100, 350*dbV*dbS/dbC*100)
}

func nPlusOne() {
	fmt.Println("② 强制流定律：N+1 查询")
	fmt.Printf("   V=101: X_db = %.0f QPS, U = %.1f%%\n", 100*101.0, 100*101*0.0002/4*100)
	fmt.Printf("   V=2  : X_db = %.0f QPS, U = %.1f%%\n", 100*2.0, 100*2*0.0002/4*100)
	fmt.Println("   访问次数降 50.5 倍，单次耗时再优化 10 倍，才是 500 倍")
	fmt.Println()
}

func interactiveLaw() {
	fmt.Println("③ 交互式响应时间定律：R = N/X - Z（N=200 用户，Z=20s）")
	fmt.Printf("   X=8 QPS → R = %.0fs\n", 200.0/8-20)
	fmt.Printf("   X=4 QPS → R = %.0fs（吞吐减半，延迟涨 6 倍）\n\n", 200.0/4-20)
}

// ---------- ② 利特尔法则 ----------

func little() {
	fmt.Println("④ 利特尔法则 L = λW 的三种用法")
	fmt.Printf("   500 QPS × 50ms  → L = %.0f 个在途\n", 500*0.05)
	fmt.Printf("   20 连接 / 50ms  → 吞吐上限 = %.0f QPS\n", 20/0.05)
	fmt.Printf("   100 在途 / 800 QPS → W = %.0fms\n\n", 100.0/800*1000)
}

// ---------- ③ M/M/c 模拟 ----------

type freeTimes []float64

func (f freeTimes) Len() int           { return len(f) }
func (f freeTimes) Less(i, j int) bool { return f[i] < f[j] }
func (f freeTimes) Swap(i, j int)      { f[i], f[j] = f[j], f[i] }
func (f *freeTimes) Push(x any)        { *f = append(*f, x.(float64)) }
func (f *freeTimes) Pop() any {
	old := *f
	v := old[len(old)-1]
	*f = old[:len(old)-1]
	return v
}

type event struct {
	t float64
	d int
}

// simulate 模拟 M/M/c：lam 到达率(个/秒)，mu 服务率(个/秒)，c 个服务台。
// 返回时间平均在系统数 L、平均停留时间 W、平均排队时间 Wq、模拟总时长。
func simulate(lam, mu float64, c, n int, seed int64) (L, W, Wq, horizon float64) {
	rng := rand.New(rand.NewSource(seed))
	free := make(freeTimes, c) // 每个服务台的下一次空闲时刻
	arr := make([]float64, n)
	start := make([]float64, n)
	fin := make([]float64, n)
	t := 0.0
	for i := 0; i < n; i++ {
		t += rng.ExpFloat64() / lam // 下一次到达
		svc := rng.ExpFloat64() / mu
		earliest := heap.Pop(&free).(float64) // 最早空闲的服务台
		arr[i] = t
		start[i] = math.Max(t, earliest) // 排队：等到有服务台空出来
		fin[i] = start[i] + svc
		heap.Push(&free, fin[i])
	}
	for _, f := range fin { // 最后一个到达的请求不一定最后结束
		if f > horizon {
			horizon = f
		}
	}

	// 对 N(t) 做积分，得到时间平均在系统数
	evs := make([]event, 0, 2*n)
	for i := 0; i < n; i++ {
		evs = append(evs, event{arr[i], +1}, event{fin[i], -1})
	}
	sort.Slice(evs, func(i, j int) bool { return evs[i].t < evs[j].t })
	area, cur, last := 0.0, 0, 0.0
	for _, e := range evs {
		area += float64(cur) * (e.t - last)
		cur += e.d
		last = e.t
	}
	for i := 0; i < n; i++ {
		W += fin[i] - arr[i]
		Wq += start[i] - arr[i]
	}
	return area / horizon, W / float64(n), Wq / float64(n), horizon
}

// erlangC 返回 M/M/c 的排队概率（到达后需要等待的概率），a = lam/mu 是「到达负载」。
func erlangC(c int, a float64) float64 {
	sum, fact := 0.0, 1.0
	for k := 0; k < c; k++ {
		if k > 0 {
			fact *= float64(k)
		}
		sum += math.Pow(a, float64(k)) / fact
	}
	fact *= float64(c) // 补上 c!
	top := math.Pow(a, float64(c)) / fact * float64(c) / (float64(c) - a)
	return top / (sum + top)
}

func mmc() {
	fmt.Println("⑤ M/M/c：模拟 vs Erlang C（S=10ms，每台利用率 80%，各 100 万请求）")
	fmt.Printf("   %-2s %-5s %-9s %-9s %-9s %-8s %-8s\n", "c", "λ", "Wq实测", "Wq理论", "W实测", "L", "λeff×W")
	for i, c := range []int{1, 2, 4} {
		lam := 80.0 * float64(c)
		L, W, Wq, horizon := simulate(lam, 100, c, 1000000, int64(42+i*1000))
		rho := lam / (100 * float64(c))
		wqTheory := erlangC(c, lam/100) * 0.01 / (float64(c) * (1 - rho))
		lambdaEff := 1000000 / horizon
		fmt.Printf("   %-2d %-5.0f %-9.2f %-9.2f %-9.2f %-8.3f %-8.3f\n",
			c, lam, Wq*1000, wqTheory*1000, W*1000, L, lambdaEff*W)
	}
	fmt.Println()
}

// ---------- ④ 均值 → P99 ----------

func tail() {
	fmt.Println("⑥ M/M/1：均值、P99、P999（S=10ms，t_q = -ln(1-q)·W）")
	fmt.Printf("   %-5s %-8s %-9s %-9s %-9s\n", "ρ", "W(ms)", "P99(ms)", "P999(ms)", "P99/W")
	for _, rho := range []float64{0.5, 0.7, 0.8, 0.9, 0.95} {
		w := 10.0 / (1 - rho)
		t99 := -math.Log(1-0.99) * w
		t999 := -math.Log(1-0.999) * w
		fmt.Printf("   %-5.2f %-8.1f %-9.1f %-9.1f %-9.2f\n", rho, w, t99, t999, t99/w)
	}
	fmt.Println()
}

// ---------- ⑤ 变异性 ----------

func variability() {
	fmt.Println("⑦ M/G/1（P-K）：ρ=0.8，S=10ms，Wq = 40ms × (1+Cs²)/2")
	for _, cs := range []float64{0, 0.5, 1, 2, 5} {
		fmt.Printf("   Cs=%-4.1f Wq = %6.1fms\n", cs, 40*(1+cs*cs)/2)
	}
	fmt.Println("⑧ G/G/1（Kingman）：Wq = 40ms × (Ca²+Cs²)/2")
	for _, p := range [][2]float64{{1, 1}, {0.5, 0.5}, {2, 2}, {2, 0.5}} {
		fmt.Printf("   Ca=%.1f Cs=%.1f Wq = %6.1fms\n", p[0], p[1], 40*(p[0]*p[0]+p[1]*p[1])/2)
	}
	fmt.Println()
}

// ---------- ⑥ 合并队列 ----------

func mergedQueue() {
	fmt.Println("⑨ 4 台机器、总 320 QPS、每台 80%、S=10ms")
	fmt.Printf("   各自排队 M/M/1：Wq = %.1fms\n", 0.8*10/(1-0.8))
	fmt.Printf("   共享队列 M/M/4：Wq = %.2fms\n", erlangC(4, 3.2)*10/(4*0.2))
	fmt.Printf("   倍数：%.1f×\n", (0.8*10/(1-0.8))/(erlangC(4, 3.2)*10/(4*0.2)))
	fmt.Printf("   %-8s %-10s %-10s\n", "服务台c", "C(c,a)", "Wq(ms)")
	for _, c := range []int{1, 2, 4, 8} {
		a := 0.8 * float64(c)
		cc := erlangC(c, a)
		fmt.Printf("   %-8d %-10.3f %-10.2f\n", c, cc, cc*10/(float64(c)*0.2))
	}
	fmt.Println()
}

// ---------- ⑦ USL ----------

func usl() {
	const sigma, kappa = 0.05, 0.001
	fmt.Println("⑩ USL：C(N) = N / (1 + σ(N-1) + κN(N-1))，σ=0.05，κ=0.001")
	fmt.Printf("   %-6s %-10s %-8s\n", "N", "C(N)", "每核效率")
	for _, n := range []int{1, 2, 4, 8, 16, 32, 48, 64} {
		fn := float64(n)
		c := fn / (1 + sigma*(fn-1) + kappa*fn*(fn-1))
		fmt.Printf("   %-6d %-10.2f %3.0f%%\n", n, c, c/fn*100)
	}
	fmt.Println()
}

func main() {
	bottleneck()
	nPlusOne()
	interactiveLaw()
	little()
	mmc()
	tail()
	variability()
	mergedQueue()
	usl()
}
