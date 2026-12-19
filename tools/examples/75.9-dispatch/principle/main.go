// 75.9 末端配送与调度 —— 原理版：站点网格内 8 张即配订单，4 名在线骑手（另有 1 名请假），
// 对比「按订单号轮询平均分」的朴素派单与「时间窗 + 容量 + 插入式合单」的调度，并演示骑手下线后回池重派。
// 纯标准库，零外部依赖；数字为题目给定的示例模型（距离公里、时间分钟、重量箱）。
package main

import (
	"fmt"
	"math"
	"sort"
)

type Order struct {
	ID       string
	X, Y     float64 // 配送点坐标（公里），站点在 (0,0)
	Weight   int     // 箱
	WinStart int     // 时间窗开始（分钟，从 0 起算）
	WinEnd   int     // 时间窗截止（分钟）
}

type Rider struct {
	ID       string
	Online   bool
	Capacity int // 一趟最多带几箱
}

const (
	speedKmPerMin = 0.333 // 约 20 公里/小时
	serviceMin    = 3.0   // 每单交接 3 分钟
)

type Stop struct {
	OrderID string
	ETA     float64
	Late    bool
}

type Route struct {
	RiderID string
	Stops   []Stop
	Km      float64
}

func dist(ax, ay, bx, by float64) float64 {
	return math.Hypot(ax-bx, ay-by)
}

// 按给定顺序评估一条路线：从站点 (0,0) 出发，依次到各配送点
func evalRoute(r Rider, orderSeq []Order, byID map[string]Order) (Route, bool) {
	curX, curY, t := 0.0, 0.0, 0.0
	wt := 0
	rt := Route{RiderID: r.ID}
	for _, o := range orderSeq {
		o = byID[o.ID]
		d := dist(curX, curY, o.X, o.Y)
		t += d / speedKmPerMin
		rt.Km += d
		eta := math.Max(t+serviceMin, float64(o.WinStart)) // 早到就等到时间窗开始
		late := eta > float64(o.WinEnd)+1e-9
		rt.Stops = append(rt.Stops, Stop{OrderID: o.ID, ETA: eta, Late: late})
		t = eta
		curX, curY = o.X, o.Y
		wt += o.Weight
	}
	return rt, wt <= r.Capacity
}

func routeKm(r Rider, orderSeq []Order, byID map[string]Order) float64 {
	rt, _ := evalRoute(r, orderSeq, byID)
	return rt.Km
}

// 插入式派单：订单按时间窗截止升序；对每张订单，试着插入每个在线骑手路线的每个位置，
// 选「插入后载重不超容量 且 该骑手全路线不超时 且 总里程增量最小」的位置
func dispatchOptimized(orders []Order, riders []Rider) (map[string][]Order, []Order) {
	byID := map[string]Order{}
	for _, o := range orders {
		byID[o.ID] = o
	}
	seqs := map[string][]Order{} // riderID -> 路线
	for _, r := range riders {
		seqs[r.ID] = nil
	}
	sorted := append([]Order{}, orders...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].WinEnd != sorted[j].WinEnd {
			return sorted[i].WinEnd < sorted[j].WinEnd
		}
		return sorted[i].ID < sorted[j].ID
	})
	var unassigned []Order
	for _, o := range sorted {
		bestRider, bestPos, bestDelta := "", -1, math.MaxFloat64
		for _, r := range riders {
			if !r.Online {
				continue
			}
			cur := seqs[r.ID]
			baseKm := routeKm(r, cur, byID)
			for pos := 0; pos <= len(cur); pos++ {
				cand := make([]Order, 0, len(cur)+1)
				cand = append(cand, cur[:pos]...)
				cand = append(cand, o)
				cand = append(cand, cur[pos:]...)
				rt, okCap := evalRoute(r, cand, byID)
				if !okCap {
					continue // 容量约束：载重超了直接不行
				}
				late := false
				for _, s := range rt.Stops {
					if s.Late {
						late = true
						break
					}
				}
				if late {
					continue // 时间窗约束：这一插会把别的单挤超时
				}
				delta := rt.Km - baseKm
				if delta < bestDelta-1e-9 {
					bestDelta, bestRider, bestPos = delta, r.ID, pos
				}
			}
		}
		if bestRider == "" {
			unassigned = append(unassigned, o) // 无骑手可接：转第三方或次日达，不硬塞
			continue
		}
		cur := seqs[bestRider]
		cand := make([]Order, 0, len(cur)+1)
		cand = append(cand, cur[:bestPos]...)
		cand = append(cand, o)
		cand = append(cand, cur[bestPos:]...)
		seqs[bestRider] = cand
	}
	return seqs, unassigned
}

// 朴素派单：按订单号轮询分给在线骑手，路线就按订单号顺序，不看时间窗、不合单、不查容量
func dispatchNaive(orders []Order, riders []Rider) map[string][]Order {
	var active []Rider
	for _, r := range riders {
		if r.Online {
			active = append(active, r)
		}
	}
	seqs := map[string][]Order{}
	for i, o := range orders {
		r := active[i%len(active)]
		seqs[r.ID] = append(seqs[r.ID], o)
	}
	return seqs
}

func summarize(seqs map[string][]Order, riders []Rider, orders []Order) (late, cnt int, km float64) {
	byID := map[string]Order{}
	for _, o := range orders {
		byID[o.ID] = o
	}
	for _, r := range riders {
		if !r.Online {
			continue
		}
		rt, _ := evalRoute(r, seqs[r.ID], byID)
		km += rt.Km
		for _, s := range rt.Stops {
			cnt++
			if s.Late {
				late++
			}
		}
	}
	return
}

func printRoutes(title string, seqs map[string][]Order, riders []Rider, orders []Order) {
	byID := map[string]Order{}
	for _, o := range orders {
		byID[o.ID] = o
	}
	fmt.Println(title)
	for _, r := range riders {
		if !r.Online {
			fmt.Printf("  %s 休息（请假下线）\n", r.ID)
			continue
		}
		seq := seqs[r.ID]
		if len(seq) == 0 {
			fmt.Printf("  %s：空闲\n", r.ID)
			continue
		}
		rt, okCap := evalRoute(r, seq, byID)
		fmt.Printf("  %s：共 %d 单，里程 %.1f 公里，载重 %d/%d 箱，%s\n",
			r.ID, len(seq), rt.Km, func() int {
				w := 0
				for _, o := range seq {
					w += o.Weight
				}
				return w
			}(), r.Capacity, map[bool]string{true: "载重合规", false: "超载"}[okCap])
		for _, s := range rt.Stops {
			o := byID[s.OrderID]
			flag := "准点"
			if s.Late {
				flag = fmt.Sprintf("超时 %.1f 分钟", s.ETA-float64(o.WinEnd))
			}
			fmt.Printf("     %s ETA %.1f 分钟，时间窗 [%d,%d]，%s\n", s.OrderID, s.ETA, o.WinStart, o.WinEnd, flag)
		}
	}
}

func main() {
	orders := []Order{
		{"O1", 2.5, 1.25, 2, 0, 40},
		{"O2", 5.0, 2.5, 2, 10, 50},
		{"O3", 1.25, 5.0, 1, 15, 60},
		{"O4", 7.5, 5.0, 2, 20, 70},
		{"O5", 3.75, 3.75, 1, 0, 45},
		{"O6", 6.25, 1.25, 2, 25, 75},
		{"O7", 0.5, 2.0, 1, 5, 25},
		{"O8", 8.0, 6.5, 2, 30, 90},
	}
	riders := []Rider{
		{"R1", true, 6}, {"R2", true, 6}, {"R3", true, 6}, {"R4", true, 6}, {"R5", false, 6},
	}

	fmt.Println("== 1. 站点与网格：站点 (0,0)，速度 0.333 公里/分钟（约 20km/h），每单交接 3 分钟 ==")
	for _, o := range orders {
		fmt.Printf("  %s 坐标(%.1f,%.1f) 重量 %d 箱 时间窗 [%d,%d] 分钟，直线距离 %.2f 公里\n",
			o.ID, o.X, o.Y, o.Weight, o.WinStart, o.WinEnd, dist(0, 0, o.X, o.Y))
	}
	fmt.Printf("在线骑手：R1~R4（每人一趟最多 6 箱），R5 请假下线\n\n")

	fmt.Println("== 2. 朴素派单：按订单号轮询平均分给 4 名在线骑手，不管时间窗/顺路/容量 ==")
	naive := dispatchNaive(orders, riders)
	printRoutes("朴素派单路线：", naive, riders, orders)
	nLate, nCnt, nKm := summarize(naive, riders, orders)
	fmt.Printf("朴素派单汇总：%d 单全部派出，超时 %d 单，总里程 %.1f 公里\n\n", nCnt, nLate, nKm)

	fmt.Println("== 3. 优化调度：订单按时间窗截止升序，插入式合单（容量 + 时间窗 + 里程增量最小） ==")
	opt, un := dispatchOptimized(orders, riders)
	printRoutes("优化调度路线：", opt, riders, orders)
	oLate, oCnt, oKm := summarize(opt, riders, orders)
	fmt.Printf("优化调度汇总：派出 %d 单，转第三方 %d 单，超时 %d 单，总里程 %.1f 公里\n", oCnt, len(un), oLate, oKm)
	for _, o := range un {
		fmt.Printf("  转第三方：%s（时间窗 [%d,%d]）\n", o.ID, o.WinStart, o.WinEnd)
	}
	fmt.Println()

	fmt.Println("== 4. 反例：只剩 1 名骑手 R1 在线（容量 6 箱、一趟送不完 8 单 12 箱） ==")
	only1 := []Rider{{"R1", true, 6}}
	opt1, un1 := dispatchOptimized(orders, only1)
	printRoutes("单人调度路线：", opt1, only1, orders)
	_, oneCnt, oneKm := summarize(opt1, only1, orders)
	fmt.Printf("单人调度汇总：R1 接下 %d 单，转第三方 %d 单，里程 %.1f 公里\n", oneCnt, len(un1), oneKm)
	for _, o := range un1 {
		fmt.Printf("  转第三方：%s（%d 箱，时间窗 [%d,%d]）\n", o.ID, o.Weight, o.WinStart, o.WinEnd)
	}
	fmt.Println()

	fmt.Println("== 5. 异常：骑手 R2 临时请假下线，名下订单回池，重派 ==")
	var r2Orders []Order
	for _, o := range opt["R2"] {
		r2Orders = append(r2Orders, o)
	}
	fmt.Printf("R2 名下 %d 单回池：", len(r2Orders))
	for i, o := range r2Orders {
		if i > 0 {
			fmt.Print("、")
		}
		fmt.Print(o.ID)
	}
	fmt.Println()
	riders2 := make([]Rider, len(riders))
	copy(riders2, riders)
	for i := range riders2 {
		if riders2[i].ID == "R2" {
			riders2[i].Online = false
		}
	}
	opt2, un2 := dispatchOptimized(orders, riders2)
	printRoutes("R2 下线后重新调度：", opt2, riders2, orders)
	o2Late, o2Cnt, o2Km := summarize(opt2, riders2, orders)
	fmt.Printf("重派汇总：派出 %d 单，转第三方 %d 单，超时 %d 单，总里程 %.1f 公里\n", o2Cnt, len(un2), o2Late, o2Km)
	if len(un2) > 0 {
		fmt.Printf("  转第三方：%s\n", un2[0].ID)
	}
	fmt.Println("\n== 6. 结论 ==")
	fmt.Println("末端调度不是「谁离得近给谁」：时间窗和容量是硬约束，派单要按截止时间排序、试着插入顺路位置、算里程增量；")
	fmt.Println("骑手下线时订单必须回池重派，接不住的宁可转第三方，也不要把超时单硬塞给骑手。")
}
