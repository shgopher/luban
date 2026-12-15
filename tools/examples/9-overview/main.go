// 第 9 章 CDN 与边缘 · 概论的五笔整数账：读得懂全章的尺子。
// 五笔分别对应：调度时延、命中率与费用、95 分位计费、缓存键规范化、回源合并。
// 输入均为正文给出的示例参数，不接厂商接口、不取系统时间、不用随机数，换参数可复跑。
package main

import (
	"fmt"
	"math"
	"sort"
)

// 账 1：光纤里光速按 200000 km/s（约 5 us/km 单程），看不同距离的往返时延。
func latency() {
	fmt.Println("[1] 调度时延：光纤中光速按 200000 km/s（约 5 us/km 单程）")
	fmt.Println("距离(km) 单程(ms) 往返(ms)")
	for _, km := range []int{200, 2000, 15000} {
		oneWay := float64(km) * 5e-6 * 1000 // km -> ms
		fmt.Printf("%7d %8.1f %8.1f\n", km, oneWay, oneWay*2)
	}
}

// 账 2：100 TB/月，边缘 0.02 元/GB、回源 0.08 元/GB，命中率换回源量与总费。
func hitRateCost() {
	const totalTB, edgePrice, originPrice = 100.0, 0.02, 0.08
	fmt.Println()
	fmt.Println("[2] 命中率与费用：100 TB/月，边缘 0.02 元/GB，回源 0.08 元/GB（参数示例）")
	fmt.Println("命中率  回源TB  边缘费(元)  回源费(元)  合计(元)")
	for _, hit := range []float64{0.90, 0.95, 0.98, 0.99} {
		originTB := totalTB * (1 - hit)
		edgeFee := totalTB * 1000 * edgePrice
		originFee := originTB * 1000 * originPrice
		fmt.Printf("%5.0f%% %7.1f %10.0f %11.0f %9.0f\n", hit*100, originTB, edgeFee, originFee, edgeFee+originFee)
	}
}

// 账 3：95 分位计费——20 小时里 2 小时尖峰，排序取第 ceil(0.95n) 个值。
func peakBilling() {
	samples := make([]int, 20)
	for i := range samples {
		samples[i] = 100
	}
	samples[7], samples[15] = 10000, 10000
	sorted := append([]int(nil), samples...)
	sort.Ints(sorted)
	idx := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	sum := 0
	for _, v := range samples {
		sum += v
	}
	fmt.Println()
	fmt.Println("[3] 95 分位：20 小时里 18 小时 100、2 小时 10000 Mbit/s")
	fmt.Printf("p95 = %d Mbit/s，均值 = %d Mbit/s，峰值 = %d Mbit/s\n", sorted[idx], sum/len(samples), sorted[len(sorted)-1])
}

// 账 4：缓存键规范化——5 种链接同一份 app.js，100 次请求数键数与命中。
func cacheKey() {
	// 前三种写法归一化后是 /static/app.js，后两种只是参数顺序不同。
	variants := 5
	normalized := 2
	requests := 100
	hitWhole := requests - variants // 整串入键：每种写法第一次 MISS，其余命中
	hitNorm := requests - normalized
	fmt.Println()
	fmt.Println("[4] 缓存键规范化：5 种链接指向同一份 app.js，各发 20 次共 100 次")
	fmt.Printf("整串入键      keys=%d   HIT=%d/%d hit= %.1f%%\n", variants, hitWhole, requests, float64(hitWhole)*100/float64(requests))
	fmt.Printf("规范化后入键   keys=%d   HIT=%d/%d hit= %.1f%%\n", normalized, hitNorm, requests, float64(hitNorm)*100/float64(requests))
}

// 账 5：回源合并——12 个并发 MISS，是否合并决定了回源次数与回源率。
func originPull() {
	const reqs = 12
	fmt.Println()
	fmt.Println("[5] 回源合并：12 个并发 MISS 打同一个 URL")
	fmt.Printf("不合并  回源=%d 次  回源率=%.1f%%\n", reqs, 100.0)
	fmt.Printf("合并    回源=1 次  回源率=%.1f%%\n", 100.0/reqs)
}

func main() {
	latency()
	hitRateCost()
	peakBilling()
	cacheKey()
	originPull()
}
