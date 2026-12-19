// 71.3 增补：从「附近」到派单调度 —— 原理版
// 1) 候选骑手打分（距离 / 评分 / 接单率 / 当前负载）
// 2) 逐单贪心 vs 批量最优匹配（贪心会把两个订单配成 5400m，批量只要 450m）
// 3) 一个状态机跑完：接单、超时重派、骑手离线重派、暂停开关、恢复
package main

import (
	"fmt"
	"math"
	"sort"
)

type rider struct {
	id       string
	distM    float64 // 到取货点距离
	rating   float64 // 4.0–5.0
	accept   float64 // 近 30 天接单率 0–1
	load     int     // 当前进行中订单数
	online   bool
	busyWith string // 当前占用订单，空表示空闲
}

type order struct {
	id       string
	state    string // pending / assigned / accepted / delivered
	rider    string
	attempts int
}

// 分数越高越合适：距离权重 0.55，评分 0.15，接单率 0.15，负载 0.15
func score(r *rider, distM float64) float64 {
	d := 1 - math.Min(distM/5000, 1)
	load := 1 - math.Min(float64(r.load), 3)/3
	return 0.55*d + 0.15*(r.rating/5) + 0.15*r.accept + 0.15*load
}

// 贪心：按订单顺序，每单挑分数最高的骑手
func greedyMatch(orders []string, riders []*rider, dist map[string]map[string]float64) map[string]string {
	used := map[string]bool{}
	res := map[string]string{}
	for _, o := range orders {
		best, bs := "", -1.0
		for _, r := range riders {
			if used[r.id] || !r.online || r.load >= 2 {
				continue
			}
			s := score(r, dist[o][r.id])
			if s > bs {
				bs, best = s, r.id
			}
		}
		if best != "" {
			res[o] = best
			used[best] = true
		}
	}
	return res
}

// 批量匹配：2 个订单 × 2 个骑手，枚举所有分配取总分最高
func batchMatch(orders []string, riders []*rider, dist map[string]map[string]float64) map[string]string {
	best := map[string]string{}
	bestSum := -1.0
	avail := []string{}
	for _, r := range riders {
		if r.online && r.load < 2 {
			avail = append(avail, r.id)
		}
	}
	used := map[string]bool{}
	cur := map[string]string{}
	var dfs func(i int, sum float64)
	dfs = func(i int, sum float64) {
		if i == len(orders) {
			if sum > bestSum {
				bestSum = sum
				for k, v := range cur {
					best[k] = v
				}
			}
			return
		}
		o := orders[i]
		for _, rid := range avail {
			if used[rid] {
				continue
			}
			used[rid], cur[o] = true, rid
			var rr *rider
			for _, r := range riders {
				if r.id == rid {
					rr = r
				}
			}
			dfs(i+1, sum+score(rr, dist[o][rid]))
			delete(used, rid)
			delete(cur, o)
		}
	}
	dfs(0, 0)
	return best
}

func totalDist(assign map[string]string, dist map[string]map[string]float64) float64 {
	t := 0.0
	for o, r := range assign {
		t += dist[o][r]
	}
	return t
}

func main() {
	fmt.Println("=== 1) 候选骑手打分（订单 o1，取货点在 116.4810,39.9968 附近）===")
	riders := []*rider{
		{"r1", 180, 4.9, 0.96, 0, true, ""},
		{"r2", 620, 4.7, 0.91, 1, true, "o9"},
		{"r3", 1250, 4.8, 0.88, 0, true, ""},
		{"r4", 3900, 4.5, 0.72, 0, true, ""},
		{"r5", 300, 4.4, 0.60, 2, true, "o8"},
		{"r6", 150, 5.0, 0.99, 0, false, ""}, // 离线
	}
	fmt.Printf("%-4s %8s %6s %7s %5s %6s %8s  %s\n", "id", "距离m", "评分", "接单率", "负载", "在线", "score", "结论")
	var cands []*rider
	for _, r := range riders {
		s := score(r, r.distM)
		note := "候选"
		if !r.online {
			note = "剔除：离线"
		} else if r.load >= 2 {
			note = "剔除：满单"
		} else {
			cands = append(cands, r)
		}
		fmt.Printf("%-4s %8.0f %6.1f %7.2f %5d %6v %8.4f  %s\n", r.id, r.distM, r.rating, r.accept, r.load, r.online, s, note)
	}
	sort.Slice(cands, func(i, j int) bool { return score(cands[i], cands[i].distM) > score(cands[j], cands[j].distM) })
	fmt.Printf("排序：")
	for _, r := range cands {
		fmt.Printf("%s(%.4f) ", r.id, score(r, r.distM))
	}
	fmt.Println()

	fmt.Println("\n=== 2) 逐单贪心 vs 批量匹配（两单两骑手）===")
	// 构造反例：oA 先到，r1 对 oA 略好；但 r1 是唯一离 oB 近的人
	dist := map[string]map[string]float64{
		"oA": {"r1": 200, "r2": 300},
		"oB": {"r1": 150, "r2": 5000},
	}
	rs := []*rider{
		{"r1", 0, 4.8, 0.95, 0, true, ""},
		{"r2", 0, 4.8, 0.95, 0, true, ""},
	}
	g := greedyMatch([]string{"oA", "oB"}, rs, dist)
	b := batchMatch([]string{"oA", "oB"}, rs, dist)
	fmt.Printf("逐单贪心：oA→%s (%.0fm), oB→%s (%.0fm)，总取货距离 %.0f m\n",
		g["oA"], dist["oA"][g["oA"]], g["oB"], dist["oB"][g["oB"]], totalDist(g, dist))
	fmt.Printf("批量最优：oA→%s (%.0fm), oB→%s (%.0fm)，总取货距离 %.0f m\n",
		b["oA"], dist["oA"][b["oA"]], b["oB"], dist["oB"][b["oB"]], totalDist(b, dist))
	fmt.Printf("结论：贪心先满足 oA，导致 oB 只能派给 5000m 外的 r2；批量匹配总距离从 %.0fm 降到 %.0fm\n",
		totalDist(g, dist), totalDist(b, dist))

	fmt.Println("\n=== 3) 调度状态机：接单 / 超时重派 / 骑手离线 / 暂停开关 / 履约 ===")
	// 简化状态机：创建 5 单，按事件推进
	os := map[string]*order{}
	for _, id := range []string{"o1", "o2", "o3", "o4", "o5"} {
		os[id] = &order{id: id, state: "pending"}
	}
	metric := map[string]int{}
	assign := func(o *order, r *rider, t int) {
		o.rider, o.state, r.busyWith = r.id, "assigned", o.id
		o.attempts++
		fmt.Printf("t=%3d 派单 %s → %s（第 %d 次），等待接单\n", t, o.id, r.id, o.attempts)
	}
	accept := func(o *order, r *rider, t int) {
		if o.state != "assigned" || o.rider != r.id {
			fmt.Printf("t=%3d 骑手 %s 接单 %s 失败：不是当前分配对象\n", t, r.id, o.id)
			return
		}
		o.state = "accepted"
		fmt.Printf("t=%3d 骑手 %s 接单 %s 成功\n", t, r.id, o.id)
	}
	timeout := func(o *order, r *rider, t int, newR *rider) {
		if o.state != "assigned" || o.rider != r.id {
			return
		}
		fmt.Printf("t=%3d %s 骑手 %s 30 秒未接单 → 释放回池\n", t, o.id, r.id)
		r.busyWith, o.rider, o.state = "", "", "pending"
		metric["timeout_reassign"]++
		assign(o, newR, t)
		accept(o, newR, t+5)
	}
	offline := func(o *order, r *rider, newR *rider, t int) {
		fmt.Printf("t=%3d 骑手 %s 离线，其进行中订单 %s 回池重派\n", t, r.id, o.id)
		r.online = false
		r.busyWith, o.rider, o.state = "", "", "pending"
		metric["offline_reassign"]++
		assign(o, newR, t)
		accept(o, newR, t+5)
	}
	paused := false
	tryDispatch := func(o *order, r *rider, t int) bool {
		if paused {
			metric["pause_blocked"]++
			fmt.Printf("t=%3d 调度已暂停，%s 无法派出（返回 -2，订单保持 pending）\n", t, o.id)
			return false
		}
		assign(o, r, t)
		return true
	}

	r := map[string]*rider{
		"r1": {id: "r1", rating: 4.9, accept: 0.96, online: true},
		"r2": {id: "r2", rating: 4.7, accept: 0.91, online: true},
		"r3": {id: "r3", rating: 4.8, accept: 0.88, online: true},
		"r4": {id: "r4", rating: 4.6, accept: 0.90, online: true},
		"r5": {id: "r5", rating: 4.5, accept: 0.85, online: true},
		"r6": {id: "r6", rating: 4.7, accept: 0.92, online: true},
		"r7": {id: "r7", rating: 4.8, accept: 0.93, online: true},
	}

	// o1、o2 正常派单并接单
	tryDispatch(os["o1"], r["r1"], 0)
	accept(os["o1"], r["r1"], 3)
	tryDispatch(os["o2"], r["r2"], 0)
	accept(os["o2"], r["r2"], 4)

	// o3：r3 未接单超时 → 改派 r4
	tryDispatch(os["o3"], r["r3"], 10)
	timeout(os["o3"], r["r3"], 40, r["r4"])

	// o4：分配给 r5 并接单，但 r5 途中离线 → 改派 r6
	tryDispatch(os["o4"], r["r5"], 50)
	accept(os["o4"], r["r5"], 52)
	offline(os["o4"], r["r5"], r["r6"], 60)

	// o5：调度暂停期间到达，无法派出；恢复后派给 r7
	paused = true
	tryDispatch(os["o5"], r["r7"], 70)
	paused = false
	fmt.Printf("t=%3d 恢复调度（移除 dispatch:paused）\n", 90)
	tryDispatch(os["o5"], r["r7"], 90)
	accept(os["o5"], r["r7"], 92)

	accepted, pending := 0, 0
	for _, o := range os {
		if o.state == "accepted" {
			accepted++
		} else if o.state == "pending" {
			pending++
		}
	}
	fmt.Println("\n=== 4) 履约闭环指标 ===")
	fmt.Printf("订单总数=%d 已接单=%d 待派单=%d 一次派成=%d 超时重派=%d 离线重派=%d 暂停拦截=%d\n",
		len(os), accepted, pending, accepted-metric["timeout_reassign"]-metric["offline_reassign"],
		metric["timeout_reassign"], metric["offline_reassign"], metric["pause_blocked"])
	fmt.Println("结论：附近查询只解决「谁在附近」；派单必须补上原子占位、接单超时回收、骑手离线回池、暂停开关与闭环指标，否则会重复派单或订单永久卡住。")
}
