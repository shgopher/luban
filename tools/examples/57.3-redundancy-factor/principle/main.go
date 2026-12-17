package main

import (
	"fmt"
	"math"
)

func verdict(nodes int, peak, perNode float64) string {
	if float64(nodes)*perNode >= peak {
		return "能扛"
	}
	return "过载"
}

func main() {
	const (
		peakQPS = 9000.0 // 大促峰值：每秒 9000 个请求
		perNode = 1200.0 // 单节点安全容量：压测后留过余量，能稳定扛住的量
		azs     = 3      // 3 个可用区：一个区断电断网，不影响另外两个
	)
	base := int(math.Ceil(peakQPS / perNode)) // 刚好够用：⌈9000/1200⌉ = 8 台
	fmt.Printf("峰值 %.0f QPS，单节点 %.0f QPS，刚好够用 N=%d 台\n\n", peakQPS, perNode, base)
	azFactor := 1.0 / (1 - 1.0/azs) // 跨 3 AZ 系数：1/(1-1/3)=1.5
	rows := []struct {
		name  string
		az    bool
		extra int
	}{
		{"N", false, 0}, {"N+1", false, 1}, {"N+2", false, 2},
		{"3AZ", true, 0}, {"3AZ+N+1", true, 1},
	}
	fmt.Printf("%-9s %-9s %-6s %-8s %-8s\n", "配置", "冗余系数", "节点", "挂1台后", "挂1AZ后")
	for _, r := range rows {
		nodes := base
		if r.az {
			nodes = int(math.Ceil(peakQPS * azFactor / perNode)) // ⌈9000×1.5/1200⌉=12
		}
		total := nodes + r.extra
		ratio := float64(total) / float64(base) // 冗余系数 = 装机容量 ÷ 刚好够用容量
		after1 := verdict(total-1, peakQPS, perNode)
		leftAZ, afterAZ := 0, "过载"
		if r.az { // 挂掉节点最多的那个 AZ，剩下多少台
			leftAZ = total - int(math.Ceil(float64(total)/float64(azs)))
			afterAZ = verdict(leftAZ, peakQPS, perNode)
		}
		fmt.Printf("%-9s %-9.3f %-6d %-8s %-8s\n", r.name, ratio, total, after1, afterAZ)
	}
}
