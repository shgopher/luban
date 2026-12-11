// 46.3 数据一致性分级 · 陈旧预算核算
// 把“每个数据集允许多旧”拆到链路的每一跳（缓存、索引、数仓分层），
// 累加后和业务容忍值比一次账：超了就砍一跳，砍哪一跳看瓶颈。
package main

import "fmt"

type hop struct {
	name    string
	maxLagS float64 // 这一跳最多花掉多少秒陈旧预算
}

type dataset struct {
	name       string
	sloMaxLagS float64 // 业务能容忍的最坏陈旧
	hops       []hop
}

var datasets = []dataset{
	{"账户余额", 0.1, []hop{{"主库读", 0}, {"缓存(不启用)", 0}}},
	{"订单状态(用户自己的)", 1.0, []hop{{"写后读主", 0}, {"列表页缓存", 0.4}, {"搜索索引", 1.5}}},
	{"商品价格", 5.0, []hop{{"主库", 0}, {"CDN 缓存", 3.0}, {"搜索索引", 1.5}}},
	{"销量看板", 300.0, []hop{{"数仓 DWD", 60}, {"DWS 汇总", 180}}},
	{"运营报表", 86400.0, []hop{{"T+1 批处理", 86400}}},
}

func main() {
	fmt.Printf("%-24s %-10s %-10s %-10s %s\n", "数据集", "业务容忍", "链路累计", "判定", "瓶颈跳")
	over := 0
	for _, d := range datasets {
		sum := 0.0
		worst := ""
		worstLag := -1.0
		for _, h := range d.hops {
			sum += h.maxLagS
			if h.maxLagS > worstLag {
				worstLag = h.maxLagS
				worst = h.name
			}
		}
		verdict := "达标"
		if sum > d.sloMaxLagS {
			verdict = "超预算"
			over++
		}
		fmt.Printf("%-24s %-10s %-10s %-10s %s\n", d.name,
			fmt.Sprintf("%.1fs", d.sloMaxLagS), fmt.Sprintf("%.1fs", sum), verdict, worst)
	}
	fmt.Printf("\n超预算 %d 个数据集。砍的顺序：缓存 TTL > 搜索索引延迟 > 数仓分层数；主库读最后动。\n", over)
}
