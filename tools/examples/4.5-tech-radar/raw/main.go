// 原理版：把「证据等级 + 适用前提 + 退出条件」三件事折算成环位。
// 输入固定 5 个条目，输出可手算的整数结论；纯标准库，go run 即跑。
package main

import "fmt"

// 环位从高到低：adopt=3, trial=2, assess=1, hold=0
var ringName = map[int]string{3: "Adopt", 2: "Trial", 1: "Assess", 0: "Hold"}

type item struct {
	name     string
	evidence int // L0=0 L1=1 L2=2 L3=3
	hasWhen  bool // 写了适用前提
	hasExit  bool // 写了退出条件
	verdict  string // 人工结论：keep/drop
}

// ringOf 就是雷达的判定规则：三步，每步只加一个条件。
// 1) 有明确失败证据或人工判 drop -> Hold
// 2) 没写适用前提 -> 最多 Assess（没有前提的结论是广告）
// 3) 证据等级封顶：L0->Assess, L1->Trial, L2/L3->Adopt；没写退出条件再降一级
func ringOf(it item) int {
	if it.verdict == "drop" {
		return 0
	}
	if !it.hasWhen {
		return 1
	}
	cap := map[int]int{0: 1, 1: 2, 2: 3, 3: 3}[it.evidence]
	if !it.hasExit && cap > 1 {
		cap--
	}
	return cap
}

func main() {
	items := []item{
		{"向量库替换", 0, true, false, "keep"}, // L0 官方文档，无退出条件
		{"Redpanda 试点", 0, true, true, "keep"}, // L0 二手证据，有前提有退出
		{"gRPC 内部调用", 2, true, true, "keep"}, // L2 自家灰度 4 周
		{"Kafka 存量", 3, false, false, "keep"}, // 在用但没登记前提
		{"某新 ORM", 1, true, false, "drop"}, // POC 后判定不用
	}
	count := map[int]int{}
	fmt.Println("条目              证据  前提  退出  结论   环位")
	for _, it := range items {
		r := ringOf(it)
		count[r]++
		fmt.Printf("%-16s  L%d   %t   %t   %-5s  %s\n",
			it.name, it.evidence, it.hasWhen, it.hasExit, it.verdict, ringName[r])
	}
	fmt.Printf("合计 Adopt=%d Trial=%d Assess=%d Hold=%d\n",
		count[3], count[2], count[1], count[0])
	fmt.Printf("容量闸门 Trial<=3 通过=%t；条目 5 在 20-40 区间外，示例只做判定演示\n", count[2] <= 3)
}
