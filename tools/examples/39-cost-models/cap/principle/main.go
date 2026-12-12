package main

// 原理版：只算「电商」这一条 24 小时曲线，把三种买法的账单并排打出来。
// 与 ../main.go 的生产版同源：输入相同、公式相同，只是去掉了另外两条曲线和账本换算。
import (
	"fmt"
	"math"
)

func main() {
	load := []float64{300, 260, 240, 230, 250, 350, 600, 900, 1200, 1400, 1500, 1600,
		1500, 1450, 1400, 1500, 1700, 2000, 2300, 2600, 2800, 2200, 1500, 800}

	const (
		nodeCap    = 100.0 // 单节点安全容量：标称 143 QPS 按 70% 水位折算
		fixed      = 800.0 // 元/节点·月
		days       = 30.0  // 用量按月 30 天估算
		monthHours = 730.0 // 单价按年平均月 730 小时折算
		mul        = 1.6   // 弹性时价是固定折算时价的 1.6 倍
	)
	hour := fixed / monthHours * mul // 1.7534 元/节点·小时（输出显示 1.75）

	peak, sum := 0.0, 0.0
	for _, q := range load {
		sum += q
		if q > peak {
			peak = q
		}
	}
	avg := sum / float64(len(load))
	n := int(math.Ceil(peak / nodeCap))
	a := float64(n) * fixed

	best := math.Inf(1)
	for k := 0; k <= n; k++ {
		extra := 0.0
		for _, q := range load {
			if q > float64(k)*nodeCap {
				extra += (q - float64(k)*nodeCap) / nodeCap
			}
		}
		if c := float64(k)*fixed + extra*hour*days; c < best {
			best = c
		}
	}
	c := 0.0
	for _, q := range load {
		c += q / nodeCap * hour * days
	}

	fmt.Printf("均值 %.0f QPS，峰值 %.0f QPS，峰均比 %.2f\n", avg, peak, peak/avg)
	fmt.Printf("A 按峰值固定买：%d 台，%.0f 元/月\n", n, a)
	fmt.Printf("B 基线固定+弹性补峰：%.0f 元/月（比 A 省 %.0f%%）\n", best, (1-best/a)*100)
	fmt.Printf("C 全部按小时弹性：%.0f 元/月（相对 A 节省 %+.0f%%）\n", c, (1-c/a)*100)
}
