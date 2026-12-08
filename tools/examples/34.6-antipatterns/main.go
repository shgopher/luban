package main

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Row struct {
	Name string
	N    int
}

// concat 是反模式：字符串不可变，每次 += 都分配新串并复制整个前缀。
func concat(rs []Row) string {
	var s string
	for _, r := range rs {
		s += r.Name + "," + strconv.Itoa(r.N) + "\n"
	}
	return s
}

// builder 是对的写法：一次按估算容量分配，之后只追加。
func builder(rs []Row) string {
	var b strings.Builder
	b.Grow(len(rs) * 24)
	for _, r := range rs {
		b.WriteString(r.Name)
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(r.N))
		b.WriteByte('\n')
	}
	return b.String()
}

// pct 取第 p 百分位（p=0.99 就是 P99），用最近秩法，不插值。
func pct(sorted []time.Duration, p float64) time.Duration {
	i := int(p * float64(len(sorted)-1))
	return sorted[i]
}

func main() {
	// ① 平均值把 2% 的慢请求藏起来了
	const n = 1_000_000
	lat := make([]time.Duration, 0, n)
	rng := rand.New(rand.NewSource(42))
	var sum time.Duration
	for i := 0; i < n; i++ {
		var d time.Duration
		if rng.Float64() < 0.02 {
			d = 2 * time.Second
		} else {
			d = 20 * time.Millisecond
		}
		lat = append(lat, d)
		sum += d
	}
	sortDurations(lat)
	fmt.Printf("① %d 个请求：平均 %.1fms  P50 %v  P95 %v  P99 %v  最慢 %v\n",
		n, float64(sum)/float64(n)/float64(time.Millisecond),
		pct(lat, 0.50), pct(lat, 0.95), pct(lat, 0.99), lat[len(lat)-1])
	fmt.Printf("   平均看起来「才 60ms」，但有 %.1f%% 的请求在等 2 秒\n",
		100*float64(countAtLeast(lat, 2*time.Second))/float64(n))

	// ② 扇出：并行的 100 个下游，每个 1% 概率慢
	fmt.Println("\n② 扇出放大（每个下游独立、1% 概率超时）")
	for _, k := range []int{10, 20, 50, 100} {
		p := 1 - pow(1-0.01, k)
		fmt.Printf("   %3d 个下游：请求级慢概率 = 1-0.99^%d = %.1f%%\n", k, k, 100*p)
	}
	slow := 0
	rng2 := rand.New(rand.NewSource(7))
	for i := 0; i < 1_000_000; i++ {
		for k := 0; k < 100; k++ {
			if rng2.Float64() < 0.01 {
				slow++
				break
			}
		}
	}
	fmt.Printf("   蒙特卡洛 100 万次请求、每次扇出 100：实测 %.2f%%（公式 63.40%%）\n", float64(slow)/1e4)

	// ③ 同步串联：延迟相加，可用性相乘
	fmt.Println("\n③ 串行依赖：延迟相加，可用性相乘（单个 99.9%、100ms）")
	for _, k := range []int{1, 5, 10} {
		avail := pow(0.999, k)
		bad := (1 - avail) * 30 * 24 * 60
		fmt.Printf("   %2d 个串行：延迟 %4dms  可用性 %.4f%%  每月不可用 %.1f 分钟\n",
			k, k*100, avail*100, bad)
	}

	// ④ N+1：真实跑一遍「每条记录再查一次」的代价
	fmt.Println("\n④ N+1 查询（每条查一次，每次 200µs）")
	page := func(queries int) time.Duration {
		start := time.Now()
		for i := 0; i < queries; i++ {
			time.Sleep(200 * time.Microsecond) // 模拟一次索引点查
		}
		return time.Since(start)
	}
	n1 := page(101)
	batch := page(2)
	fmt.Printf("   N+1：101 次/页 = %v，批量：2 次/页 = %v，差 %.0f 倍\n",
		n1.Round(time.Microsecond), batch.Round(time.Microsecond), float64(n1)/float64(batch))
	// 利特尔法则：并发 = 到达速率 × 停留时间；U = 并发/核数
	for _, qps := range []float64{100} {
		c := qps * n1.Seconds()
		fmt.Printf("   入口 %.0f QPS、每次走到 DB：需要的并发 %.0f；4 核上 U = %.0f%%\n",
			qps, c, 100*c/4)
	}

	// ⑤ 重试放大：三层各重试 3 次
	fmt.Println("\n⑤ 重试放大：三层各 1 次原始 + 2 次重试")
	fmt.Printf("   最坏请求数 = 3^3 = %d 倍\n", 3*3*3)

	// ⑥ 与示例区对账：两种拼串写法输出一致
	rs := make([]Row, 5000)
	for i := range rs {
		rs[i] = Row{Name: "sku-" + strconv.Itoa(i), N: i}
	}
	fmt.Printf("\n⑥ 5000 行拼串：两种写法长度一致 = %v（%d 字节）\n",
		len(concat(rs)) == len(builder(rs)), len(builder(rs)))
}

func sortDurations(d []time.Duration) {
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
}

func countAtLeast(d []time.Duration, x time.Duration) int {
	n := 0
	for _, v := range d {
		if v >= x {
			n++
		}
	}
	return n
}

func pow(x float64, k int) float64 {
	r := 1.0
	for i := 0; i < k; i++ {
		r *= x
	}
	return r
}
