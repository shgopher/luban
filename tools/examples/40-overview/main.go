// 第 40 章概论的教学模型：把「还能不能便宜地改」拆成能数的数字。
//
// 这不是一个可维护性的通用打分器，而是三把尺子的最小演示：
//   1. 可测试性   —— 业务规则里写死外部依赖，就有几个要连的环境
//   2. 变更耦合   —— 改一个定义，要动几个文件
//   3. 变更成本   —— 五笔账合成一个式子，最优批量能算出来
//
// 跑法：go run .     需要 Go 1.24+，无第三方依赖。
// 教学规模，数字用来看结构；真实证据在各节的生产版（见 README）。
package main

import (
	"fmt"
	"math"
)

// ---- 尺子一：可测试性 = 不连外部就能验证的程度 ----

// Clock 是可替换的时间来源。业务里直接调用 time.Now() 时，
// 测试无法指定「现在」，这就是写死的一个外部依赖。
type Clock interface {
	Now() int64
}

type fixedClock struct{ t int64 }

func (c fixedClock) Now() int64 { return c.t }

// fee 计算超时费：依赖注入后，测试用 fixedClock 就能断言，不起数据库。
func fee(start Clock, end int64, perSec int64) int64 {
	return (end - start.Now()) * perSec
}

// ---- 尺子二：耦合 = 改一处要动几处 ----

// 一张极小的「定义 → 使用它的文件」表。真实项目里这张表由 import 与调用关系得出。
var uses = map[string][]string{
	"FeeRule":  {"service.go", "handler.go", "report.go"}, // 3 处依赖这个定义
	"ClockAPI": {"service.go"},                            // 1 处依赖
}

// touchCount：改某个定义的定义，最少要动几个文件（含定义自身所在文件按使用处计）。
func touchCount(def string) int {
	return len(uses[def])
}

// ---- 尺子三：变更成本 = 摊薄的发布开销 + 批量的失败风险 ----

// p_B = 1-(1-p)^B：一批 B 个改动里至少有一个失败的概率。
func batchFailure(p float64, b int) float64 {
	return 1 - math.Pow(1-p, float64(b))
}

// cost(B) = (c + p_B*(C0 + k*B)) / B：每变更的期望成本。
func cost(c, p, c0, k float64, b int) float64 {
	return (c + batchFailure(p, b)*(c0+k*float64(b))) / float64(b)
}

func main() {
	fmt.Println("尺子一 可测试性：把时间抽成 Clock 接口后，用假时钟即可断言")
	got := fee(fixedClock{t: 100}, 106, 2)
	fmt.Printf("  fee(起点=100, 终点=106, 每秒=2) = %d（未连数据库、未 sleep）\n", got)

	fmt.Println("尺子二 变更耦合：改一个定义，要动几处")
	fmt.Printf("  改 FeeRule  → 动 %d 个文件：%v\n", touchCount("FeeRule"), uses["FeeRule"])
	fmt.Printf("  改 ClockAPI → 动 %d 个文件：%v\n", touchCount("ClockAPI"), uses["ClockAPI"])

	fmt.Println("尺子三 变更成本：c=2000, p=2%, C0=100000, k=5000")
	const c, p, c0, k = 2000.0, 0.02, 100000.0, 5000.0
	bestB, bestCost, b5 := 1, math.Inf(1), 0.0
	for b := 1; b <= 32; b++ {
		v := cost(c, p, c0, k, b)
		if v < bestCost {
			bestB, bestCost = b, v
		}
		if b == 5 {
			b5 = v
		}
	}
	fmt.Printf("  B= 1  失败概率=%.3f  每变更成本=%.0f 元\n", batchFailure(p, 1), cost(c, p, c0, k, 1))
	fmt.Printf("  B= 5  失败概率=%.3f  每变更成本=%.0f 元\n", batchFailure(p, 5), b5)
	fmt.Printf("  最优批量 B*=%d，每变更约 %.0f 元\n", bestB, bestCost)
}
