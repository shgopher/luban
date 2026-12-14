// 19.8 原理版：Zipf 热点有多集中、扩容为什么无效、加盐为什么有效。
// 无第三方依赖：go run main.go
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const (
	keyCount = 100000 // key 总数 M：写死才能复跑，缺它「前 1% 占多少」没有意义
	requests = 200000 // 请求总数 N
	seed     = 42     // 固定随机种子：同一台机器换种子结果会漂
)

// fnv1a+finalizer：把相邻 key 打散，避免「字符串相近 → 分片相近」的假热点
func hash(s string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func key(rank int) string { return fmt.Sprintf("user:%06d", rank+1) }

// cdf 返回 len=keyCount 的前缀概率数组：cdf[i] 是「抽到第 0..i 名」的概率
func cdf(alpha float64) []float64 {
	ws := make([]float64, keyCount)
	sum := 0.0
	for r := 1; r <= keyCount; r++ {
		ws[r-1] = math.Pow(float64(r), -alpha) // Zipf: 第 r 名的权重 ∝ 1/r^α
		sum += ws[r-1]
	}
	for i := range ws {
		ws[i] /= sum
		if i > 0 {
			ws[i] += ws[i-1]
		}
	}
	return ws
}

// draw 按 CDF 反变换采样：u 是 [0,1) 均匀随机数，二分找到第一个 cdf[i] >= u
func draw(prob []float64, u float64) int {
	return sort.Search(len(prob), func(i int) bool { return prob[i] >= u })
}

func concentration(alpha float64) (top1 float64, distinct int) {
	prob := cdf(alpha)
	rng := rand.New(rand.NewSource(seed))
	seen := make(map[int]bool)
	top := int(math.Ceil(keyCount * 0.01))
	for i := 0; i < requests; i++ {
		r := draw(prob, rng.Float64())
		seen[r] = true
		if r < top {
			top1++
		}
	}
	return top1 / float64(requests) * 100, len(seen)
}

// shardLoads 跑一轮请求，返回每个分片收到的请求数。
// salts>1 时给前 10 名热点 key 各加 0..salts-1 共 salts 个后缀；salts=1 表示不加盐；
// 用 i%salts 而不是随机数，是为了让回显固定可复跑（生产里用随机后缀）。
func shardLoads(shards, salts int) []int {
	prob := cdf(1.1)
	rng := rand.New(rand.NewSource(seed))
	load := make([]int, shards)
	for i := 0; i < requests; i++ {
		r := draw(prob, rng.Float64())
		k := key(r)
		if salts > 1 && r < 10 {
			k = fmt.Sprintf("%s#%d", k, i%salts)
		}
		load[int(hash(k)%uint64(shards))]++
	}
	return load
}

func report(shards, salts int) {
	load := shardLoads(shards, salts)
	max, min := 0, math.MaxInt
	for _, v := range load {
		if v > max {
			max = v
		}
		if v < min {
			min = v
		}
	}
	avg := float64(requests) / float64(shards)
	fmt.Printf("%-6d %-5d %-12d %-10.0f %-10.2f %d\n",
		shards, salts, max, avg, float64(max)/avg, min)
}

func main() {
	fmt.Printf("参数：M=%d，请求=%d，种子=%d，分片=100\n", keyCount, requests, seed)
	fmt.Println("\nZipf 集中度（前 1% 的 key 拿走多少请求）")
	fmt.Println("α      top1%      不同 key 数")
	for _, a := range []float64{0.8, 1.1, 1.4} {
		p, d := concentration(a)
		fmt.Printf("%-6.1f %-11.2f %d\n", a, p, d)
	}
	fmt.Println("\n分片实验（α=1.1，前 10 名热点 key 加盐）")
	fmt.Println("分片数 盐数  最忙分片请求 平均请求   最忙/平均  最闲分片")
	for _, c := range [][2]int{{100, 1}, {200, 1}, {400, 1}, {100, 4}, {100, 16}, {100, 64}} {
		report(c[0], c[1])
	}
}
