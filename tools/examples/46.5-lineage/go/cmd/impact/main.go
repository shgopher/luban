// 表级血缘：改一张表，下游谁会被炸到。
// 图里的边来自示例区的 SQL 解析结果；带 external 的是「血缘图外的消费方」，
// 比如 BI 看板和模型训练任务，它们不产生 SQL，只能人工登记。
package main

import (
	"fmt"
	"sort"
)

type edge struct {
	to       string
	external bool // 消费方不在 SQL 里，属于外部依赖
}

var graph = map[string][]edge{
	"ods.ods_orders":      {{to: "dwd.dwd_orders"}},
	"ods.ods_users":       {{to: "dwd.dwd_users"}},
	"dwd.dwd_users":       {{to: "dim.dim_user"}},
	"dwd.dwd_orders":      {{to: "dws.dws_sales"}, {to: "dws.dws_user_value"}, {to: "ads.ads_report"}, {to: "ads.ads_yesterday"}},
	"dim.dim_user":        {{to: "dws.dws_sales"}},
	"dws.dws_sales":       {{to: "ads.ads_report"}, {to: "ads.ads_bi_daily"}, {to: "ml.forecast_feature", external: true}},
	"dws.dws_user_value":  {{to: "ml.churn_feature", external: true}},
	"ads.ads_report":      {{to: "bi.gmv_board", external: true}, {to: "bi.ops_board", external: true}},
	"ads.ads_bi_daily":    {{to: "bi.ops_board", external: true}},
	"ads.ads_yesterday":   {{to: "bi.ops_board", external: true}},
	"ml.forecast_feature": {},
	"ml.churn_feature":    {},
	"bi.gmv_board":        {},
	"bi.ops_board":        {},
}

// impact 从 start 出发按跳数展开下游，返回每跳的节点和「最终消费方」。
func impact(start string) (byLevel map[int][]string, consumers []string) {
	byLevel = map[int][]string{}
	level := map[string]int{start: 0}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range graph[cur] {
			if _, seen := level[e.to]; seen {
				continue // 菱形依赖：ad_report 有两条上游，只算一次
			}
			level[e.to] = level[cur] + 1
			byLevel[level[e.to]] = append(byLevel[level[e.to]], e.to)
			if len(graph[e.to]) == 0 {
				consumers = append(consumers, e.to) // 没有下游 = 链条终点
			}
			queue = append(queue, e.to)
		}
	}
	return
}

func main() {
	for _, src := range []string{"ods.ods_orders", "dws.dws_sales"} {
		byLevel, consumers := impact(src)
		total := 0
		var levels []int
		for l, nodes := range byLevel {
			total += len(nodes)
			levels = append(levels, l)
		}
		sort.Ints(levels)
		sort.Strings(consumers)

		fmt.Printf("=== 改 %s：%d 个下游、%d 个最终消费方 ===\n", src, total, len(consumers))
		for _, l := range levels {
			nodes := append([]string(nil), byLevel[l]...)
			sort.Strings(nodes)
			fmt.Printf("  %d 跳：%v\n", l, nodes)
		}
		fmt.Printf("  必须通知：%v\n\n", consumers)
	}
}
