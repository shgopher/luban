// 原理版：把能力清单按边界聚合，找出未映射能力、空转边界、超载边界。
// 纯标准库、固定输入，输出确定，便于手算表与正文逐行对上。
package main

import (
	"fmt"
	"sort"
)

type capability struct {
	name     string
	boundary string
	owner    string
}

// 固定输入：9 个能力，声明 6 个边界；两个能力没有归属，营销中心没有能力接入。
var caps = []capability{
	{"订单受理", "订单中心", "交易组"},
	{"支付收款", "订单中心", "交易组"},
	{"库存预占", "库存中心", "供应链组"},
	{"信用审核", "风控中心", "风控组"},
	{"拣货打包", "履约中心", "履约组"},
	{"发货出库", "履约中心", "履约组"},
	{"开票", "财务中心", "财务组"},
	{"会员画像", "", ""}, // 未映射：谁都不管
	{"客服工单", "", ""}, // 未映射：谁都不管
}

var declaredBoundaries = []string{"订单中心", "库存中心", "风控中心", "履约中心", "财务中心", "营销中心"}

const loadLimitPct = 40 // 单边界承载上限（百分比）：团队约定值，不是行业标准

func main() {
	load := make(map[string]int)
	unmapped := []string{}
	mapped := 0
	for _, c := range caps {
		if c.boundary == "" || c.owner == "" {
			unmapped = append(unmapped, c.name)
			continue
		}
		mapped++
		load[c.boundary]++
	}

	fmt.Printf("能力总数=%d  声明边界数=%d  已映射=%d  未映射=%d\n", len(caps), len(declaredBoundaries), mapped, len(unmapped))
	fmt.Printf("未映射能力: %v\n", unmapped)

	// 按声明顺序列承载，顺带找空转边界（0 能力）与超载边界。
	maxName, maxCount := "", 0
	empty := []string{}
	over := []string{}
	for _, b := range declaredBoundaries {
		n := load[b]
		fmt.Printf("  %s=%d\n", b, n)
		if n == 0 {
			empty = append(empty, b)
		}
		if n > maxCount {
			maxName, maxCount = b, n
		}
		if mapped > 0 && n*100/mapped > loadLimitPct {
			over = append(over, b)
		}
	}
	sort.Strings(empty)
	sort.Strings(over)

	pct := 0.0
	if mapped > 0 {
		pct = float64(maxCount) * 100 / float64(mapped)
	}
	fmt.Printf("空转边界(0能力): %v\n", empty)
	fmt.Printf("最大承载: %s %d/%d=%.2f%% (上限 %d%%)\n", maxName, maxCount, mapped, pct, loadLimitPct)
	fmt.Printf("超载边界(>%d%%): %v\n", loadLimitPct, over)

	if len(unmapped) > 0 {
		fmt.Println("VERDICT=ALARM 未映射能力需补边界或明确不做")
	} else if len(over) > 0 {
		fmt.Println("VERDICT=ALARM 边界承载超上限需拆分")
	} else {
		fmt.Println("VERDICT=PASS")
	}
}
