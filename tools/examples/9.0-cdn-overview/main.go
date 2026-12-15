// 9.0 CDN 全景的四笔整数账：理论时延、命中率费用、95 分位、XOR 近邻。
// 输入均为正文给出的示例参数，不接任何厂商接口；换参数可复跑。
package main

import (
	"fmt"
	"math"
	"sort"
)

func distanceAndRTT() {
	fmt.Println("[1] 理论时延：光纤中光速按 200000 km/s（约 5 us/km 单程）")
	fmt.Println("距离(km) 单程(ms) 往返(ms)")
	for _, km := range []int{200, 2000, 15000} {
		oneWay := float64(km) * 5e-6 * 1000 // km -> ms
		fmt.Printf("%7d %8.1f %8.1f\n", km, oneWay, oneWay*2)
	}
}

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

func peakBilling() {
	samples := make([]int, 20)
	for i := range samples {
		samples[i] = 100
	}
	samples[7], samples[15] = 10000, 10000 // 20 小时里 2 小时尖峰
	sorted := append([]int(nil), samples...)
	sort.Ints(sorted)
	idx := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	sum := 0
	for _, v := range samples {
		sum += v
	}
	fmt.Println()
	fmt.Println("[3] 95 分位：20 个小时里 18 小时 100 Mbit/s、2 小时 10000 Mbit/s")
	fmt.Printf("p95 = %d Mbit/s，均值 = %d Mbit/s，峰值 = %d Mbit/s\n", sorted[idx], sum/len(samples), sorted[len(sorted)-1])
}

func xorNeighbor() {
	const target = 177 // 10110001，真 DHT 用 160 bit，这里缩到 8 bit 便于手算
	fmt.Println()
	fmt.Println("[4] XOR 近邻：目标 177 = 10110001（8 bit 手算，真 DHT 为 160 bit）")
	nodes := []struct {
		name string
		id   int
	}{{"A", 176}, {"B", 49}, {"C", 241}}
	bestName, bestDist := "", math.MaxInt
	for _, n := range nodes {
		dist := target ^ n.id
		fmt.Printf("节点 %s %3d = %08b 距离 %3d = %08b\n", n.name, n.id, n.id, dist, dist)
		if dist < bestDist {
			bestName, bestDist = n.name, dist
		}
	}
	fmt.Printf("最近的是 %s：距离 %d\n", bestName, bestDist)
}

func requestPath() {
	// 开头那个典型场景的三层状态，顺序对应：调度落点 → 边缘副本 → 控制面记录。
	edge := "上海 PoP"
	version := "v1"
	refreshedAt, publishedAt := "19:58", "20:00"
	fmt.Println()
	fmt.Println("[5] 一次请求的三个问题（典型场景，不是某家的事故记录）")
	fmt.Printf("调度=%s；边缘副本=%s；刷新=%s，发布=%s\n", edge, version, refreshedAt, publishedAt)
	if refreshedAt < publishedAt {
		fmt.Println("判定：刷新早于发布，旧副本仍在 TTL 内时就会看到旧图")
	}
}

func main() {
	distanceAndRTT()
	hitRateCost()
	peakBilling()
	xorNeighbor()
	requestPath()
}
