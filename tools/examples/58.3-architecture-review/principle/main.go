package main

import (
	"fmt"
	"os"
	"strings"
)

type design struct {
	title        string
	problem      bool
	nfrs         map[string]string // 指标名 -> 目标值（值里必须有数字）
	alternatives int
	decision     bool
	rollback     bool
	owner        string
}

// check 返回 FAIL 条数；FAIL > 0 表示材料不齐，先别排评审会。
func check(d design) int {
	numbers := 0
	for _, v := range d.nfrs {
		if strings.ContainsAny(v, "0123456789") {
			numbers++
		}
	}
	fails := 0
	bad := func(item, desc string) { fails++; fmt.Printf("  FAIL %-10s %s\n", item, desc) }
	if !d.problem {
		bad("问题定义", "没有说清解决什么问题、影响谁")
	}
	if numbers < 3 {
		bad("非功能指标", fmt.Sprintf("带数字的指标只有 %d 个，至少 3 个", numbers))
	}
	if d.alternatives < 2 {
		bad("备选方案", fmt.Sprintf("只有 %d 个备选，至少 2 个", d.alternatives))
	}
	if !d.decision {
		bad("决策后果", "没有写选了什么、放弃了什么")
	}
	if !d.rollback {
		bad("回滚方案", "没有回滚或降级路径")
	}
	if d.owner == "" {
		fmt.Println("  WARN 负责人       没有明确 owner，评审后无人跟进")
	}
	fmt.Printf("== %s：FAIL %d ==\n", d.title, fails)
	return fails
}

func main() {
	good := design{"订单服务读写分离", true,
		map[string]string{"P99": "120ms", "QPS": "8000", "可用性": "99.95%"}, 3, true, true, "order-team"}
	weak := design{"缓存换成 Redis Cluster", true,
		map[string]string{"QPS": "更高"}, 1, true, false, ""}
	if check(good)+check(weak) > 0 {
		os.Exit(1)
	}
}
