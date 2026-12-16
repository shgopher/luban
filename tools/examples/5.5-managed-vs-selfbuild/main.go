// 5.5 托管 vs 自建：成本拐点模型（原理版）
// 全部假设都是可替换的参数；单位统一为「元/年」。整数运算，无浮点误差。
package main

import "fmt"

const (
	fteFullCost   = 600000 // 1 名工程师的全成本：工资 + 社保 + 工位 + 招聘摊销
	selfHuman     = fteFullCost / 2 // 自建：0.5 FTE 花在值班/升级/补丁/备份演练上
	selfMachine   = 30000  // 自建：每节点 8C32G 机器 + 存储年成本
	selfTools     = 20000  // 自建：监控 + 备份工具 + 培训

	managedNode   = 70000  // 托管：每节点 8C32G 实例年单价
	managedEgress = 12000  // 托管：出口流量费
	managedReq    = 8000   // 托管：API 请求 / 日志摄取费
	managedHuman  = fteFullCost / 10 // 托管：仍需 0.1 FTE 看慢查询与容量
)

// 自建年度总代价 = 人力 + 工具 + 机器×节点数
func selfCost(n int) int { return selfHuman + selfTools + selfMachine*n }

// 托管年度总代价 = 出口 + 请求 + 人力 + 单价×节点数
func managedCost(n int) int { return managedEgress + managedReq + managedHuman + managedNode*n }

// 常见错算：把自建人力记成 0
func selfCostNoHuman(n int) int { return selfTools + selfMachine*n }

func cheaper(s, m int) string {
	if s < m {
		return "自建"
	}
	if s > m {
		return "托管"
	}
	return "持平"
}

func main() {
	fmt.Println("节点数  自建元/年  托管元/年  差额(自建-托管)  更省")
	for n := 1; n <= 12; n++ {
		s, m := selfCost(n), managedCost(n)
		fmt.Printf("%4d   %8d   %8d   %8d        %s\n", n, s, m, s-m, cheaper(s, m))
	}

	fixed := selfCost(0) - managedCost(0)     // 与节点数无关的固定差
	perNode := managedNode - selfMachine       // 每多一个节点，托管比自建多花的钱
	fmt.Printf("\n拐点 N* = %d  (固定差 %d ÷ 每节点差 %d)\n", fixed/perNode, fixed, perNode)

	s3, m3 := selfCost(3), managedCost(3)
	wrong3 := selfCostNoHuman(3)
	fmt.Printf("3 节点：老实算 自建 %d / 托管 %d → %s 更省 %d 元\n", s3, m3, cheaper(s3, m3), abs(s3-m3))
	fmt.Printf("若把自建人力记 0：自建看起来 %d / 托管 %d → 误判 %s 更省\n", wrong3, m3, cheaper(wrong3, m3))

	// 出口流量涨到 10 万时，拐点从 6 前移到 3
	fixedHigh := selfCost(0) - (100000 + managedReq + managedHuman)
	fmt.Printf("出口流量涨到 100000 元/年：拐点前移到 N* = %d\n", fixedHigh/perNode)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
