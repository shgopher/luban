// 61.4 原理版：20 万条 Zipf 数据在 10 个分区上的倾斜，以及加盐后倾斜比怎么变。
// 不依赖 Spark / 第三方库：go run main.go 即可复跑。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	records    = 200000 // 输入记录数
	keyCount   = 3000   // key 总数：小基数 + 头部集中，倾斜才明显
	partitions = 10     // reduce 分区数（对应 Spark 的 10 个 task）
	seed       = 42     // 固定种子，保证 Go 与 Spark 生产版拿到同一批 key
	alpha      = 1.3    // Zipf 指数：越大越向头部集中
)

// lcg 是双精度可复现的伪随机数：Go 和 Python 用同一组常数，采样序列一致。
type lcg struct{ state uint64 }

func (g *lcg) float() float64 {
	g.state = g.state*6364136223846793005 + 1442695040888963407
	return float64(g.state>>11) / (1 << 53)
}

// zipfCDF 返回前 r 名 key 的累计概率；按 1/r^alpha 生成权重。
func zipfCDF() []float64 {
	p := make([]float64, keyCount)
	total := 0.0
	for i := range p {
		p[i] = math.Pow(float64(i+1), -alpha)
		total += p[i]
	}
	acc := 0.0
	for i := range p {
		acc += p[i] / total
		p[i] = acc
	}
	p[len(p)-1] = 1 // 避免浮点误差让最后一个采样落空
	return p
}

func sample(p []float64, u float64) int {
	return sort.Search(len(p), func(i int) bool { return p[i] >= u })
}

func keyName(rank int) string { return fmt.Sprintf("k%04d", rank) }

// fnv1a 模拟「按 key 哈希取模分区」；生产里 Spark SQL 用 Murmur3，同样把相邻 key 打散。
func fnv1a(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func partitionOf(key string) int {
	return int(fnv1a(key) % uint64(partitions))
}

type result struct {
	name  string
	loads []int
	max   int
}

func run(name string, salts int) result {
	p := zipfCDF()
	rng := &lcg{state: seed}
	saltRng := &lcg{state: 20261218} // 独立盐随机流：保证不同方案读的是同一批 key
	loads := make([]int, partitions)
	for i := 0; i < records; i++ {
		k := keyName(sample(p, rng.float()))
		if salts > 1 {
			// 加盐：把同一 key 拆成 key#0..salts-1，随机分到不同分区。
			k = fmt.Sprintf("%s#%d", k, int(saltRng.float()*float64(salts)))
		}
		loads[partitionOf(k)]++
	}
	max := 0
	for _, v := range loads {
		if v > max {
			max = v
		}
	}
	return result{name: name, loads: loads, max: max}
}

// twoStage 验证「加盐 + 二次合并」和直接按原 key 聚合的结果逐 key 一致。
func twoStage(salts int) (bool, int) {
	p := zipfCDF()
	rng := &lcg{state: seed}
	saltRng := &lcg{state: 20261218}
	direct := make(map[string]int)
	salted := make(map[string]int) // 第一阶段按 key#salt 聚合
	for i := 0; i < records; i++ {
		k := keyName(sample(p, rng.float()))
		direct[k]++
		salted[fmt.Sprintf("%s#%d", k, int(saltRng.float()*float64(salts)))]++
	}
	merged := make(map[string]int) // 第二阶段去掉盐后缀再汇总
	for sk, cnt := range salted {
		base := sk[:strings.LastIndex(sk, "#")]
		merged[base] += cnt
	}
	ok := len(direct) == len(merged)
	for k, v := range direct {
		if merged[k] != v {
			ok = false
			break
		}
	}
	return ok, len(direct)
}

func topKey() (string, int) {
	p := zipfCDF()
	rng := &lcg{state: seed}
	counts := make(map[string]int)
	for i := 0; i < records; i++ {
		counts[keyName(sample(p, rng.float()))]++
	}
	best, bestN := "", 0
	for k, n := range counts {
		if n > bestN {
			best, bestN = k, n
		}
	}
	return best, bestN
}

func main() {
	avg := float64(records) / partitions
	fmt.Printf("参数：records=%d keys=%d alpha=%.1f partitions=%d seed=%d\n",
		records, keyCount, alpha, partitions, seed)
	k, n := topKey()
	fmt.Printf("分布：最高频 key=%s 出现 %d 次，占全量 %.1f%%\n\n", k, n, float64(n)/records*100)
	fmt.Println("方案            最大分区    平均   倾斜比(max/avg)")
	for _, c := range []struct {
		name  string
		salts int
	}{
		{"未加盐", 1},
		{"加盐 10", 10},
		{"加盐 100", 100},
	} {
		r := run(c.name, c.salts)
		fmt.Printf("%-14s %8d %8.0f %8.2fx\n", r.name, r.max, avg, float64(r.max)/avg)
	}
	ok, keys := twoStage(10)
	fmt.Printf("\n加盐 10 后做二次合并：与原结果逐 key 一致=%v（%d 个 key，合计 %d 条）\n",
		ok, keys, records)
}