// 列级血缘：沿「列」而不是「表」走图。
// 边上的一句人话：src 这个列被用来算出 dst 这个列。
// 同一张表的两个列可以是完全不相干的两条链，这是表级血缘看不出来的。
package main

import (
	"fmt"
	"sort"
	"strings"
)

// 下面 9 行是 parse/lineage_sqlglot.py 从 sql/0*.sql 里拆出来的 29 条边中
// 与金额相关的那一截，其余列（order_id / status / dt）省掉了。
var up = map[string][]string{ // dst -> src（谁算出我）
	"dwd.dwd_orders.gmv":        {"ods.ods_orders.amount"},
	"dwd.dwd_orders.net_amount": {"ods.ods_orders.amount", "ods.ods_orders.refund_amount"},
	"dws.dws_sales.gmv":         {"dwd.dwd_orders.gmv"},
	"dws.dws_sales.net_gmv":     {"dwd.dwd_orders.net_amount"},
	"dws.dws_user_value.ltv":    {"dwd.dwd_orders.net_amount"},
	"ads.ads_report.gmv":        {"dws.dws_sales.gmv"},
	"ads.ads_report.net_gmv":    {"dws.dws_sales.net_gmv"},
	"ads.ads_report.arpu":       {"dws.dws_sales.gmv"},
	"ads.ads_bi_daily.gmv":      {"dws.dws_sales.net_gmv"},
}

func sources(col string, depth int, path string) {
	if len(up[col]) == 0 {
		if strings.HasPrefix(col, "ods.") {
			fmt.Printf("%s⏹ %s 是 ODS 源头，追到这里结束\n", path, col)
			return
		}
		fmt.Printf("%s⚠ 断链：%s 是中间层却没有上游列\n", path, col)
		return
	}
	for _, src := range up[col] {
		fmt.Printf("%s%s ← %s\n", path, col, src)
		sources(src, depth+1, path+"  ")
	}
}

// downstream 反向展开：这个列改了，哪些列会跟着变。
func downstream(col string) []string {
	var out []string
	seen := map[string]bool{col: true}
	queue := []string{col}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for dst, srcs := range up {
			for _, s := range srcs {
				if s == cur && !seen[dst] {
					seen[dst] = true
					out = append(out, dst)
					queue = append(queue, dst)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func main() {
	fmt.Println("=== 追源：两个报表的 gmv 分别来自哪一列 ===")
	for _, col := range []string{"ads.ads_report.gmv", "ads.ads_bi_daily.gmv"} {
		fmt.Printf("%s\n", col)
		sources(col, 0, "  ")
	}

	fmt.Println("\n=== 影响面：改 ods.ods_orders.refund_amount ===")
	hit := downstream("ods.ods_orders.refund_amount")
	fmt.Printf("%d 列会变：\n", len(hit))
	for _, h := range hit {
		fmt.Printf("  - %s\n", h)
	}
	reports := 0
	for _, h := range hit {
		if strings.HasPrefix(h, "ads.") {
			reports++
		}
	}
	fmt.Printf("其中 %d 个列直接出现在报表里\n", reports)
}
