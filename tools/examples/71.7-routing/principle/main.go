// 71.7 路径规划与导航：原理版（纯标准库）
// 跑法：go run .
// 9 个路口 12 条双向路段（其中 1 条单行），Dijkstra 的状态是 (路口, 驶入的边)，
// 这样才能处理「左转/右转禁行」这种依赖来向的约束。
package main

import (
	"container/heap"
	"fmt"
	"math"
)

type Node struct {
	ID       string
	Lat, Lng float64
}

type Edge struct {
	ID, From, To, Name string
	SpeedKMH           float64
	OneWay             bool // true 时只允许 From→To
}

type PubEdge struct {
	Edge
	LenM  float64
	TimeS float64
}

func distM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

func bearing(lat1, lng1, lat2, lng2 float64) float64 {
	rad := math.Pi / 180
	y := math.Sin((lng2-lng1)*rad) * math.Cos(lat2*rad)
	x := math.Cos(lat1*rad)*math.Sin(lat2*rad) - math.Sin(lat1*rad)*math.Cos(lat2*rad)*math.Cos((lng2-lng1)*rad)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}

func dirName(b float64) string {
	switch {
	case b >= 337.5 || b < 22.5:
		return "北"
	case b < 67.5:
		return "东北"
	case b < 112.5:
		return "东"
	case b < 157.5:
		return "东南"
	case b < 202.5:
		return "南"
	case b < 247.5:
		return "西南"
	case b < 292.5:
		return "西"
	default:
		return "西北"
	}
}

func turnName(from, to float64) string {
	d := math.Mod(to-from+540, 360) - 180
	switch {
	case math.Abs(d) <= 30:
		return "直行"
	case d > 30 && d <= 150:
		return "右转"
	case d < -30 && d >= -150:
		return "左转"
	default:
		return "掉头"
	}
}

type State struct {
	Node     string
	PrevEdge string
	Cost     float64
	Path     []PubEdge // 已经走过的有向路段
}

type pq []State

func (p pq) Len() int           { return len(p) }
func (p pq) Less(i, j int) bool { return p[i].Cost < p[j].Cost }
func (p pq) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *pq) Push(x any)        { *p = append(*p, x.(State)) }
func (p *pq) Pop() any          { old := *p; n := len(old); x := old[n-1]; *p = old[:n-1]; return x }

type Constraint struct {
	NoTurn  [][2]string // 禁止 [驶入边, 驶出边]
	Blocked map[string]bool
}

type Result struct {
	Edges []PubEdge
	Cost  float64 // 秒（time 模式）或米（dist 模式）
	Dist  float64
}

func route(nodes map[string]Node, adj map[string][]PubEdge, from, to string, c Constraint, byTime bool) (Result, bool) {
	start := State{Node: from, PrevEdge: "", Cost: 0}
	h := &pq{start}
	best := map[string]float64{}
	var goal *State
	for h.Len() > 0 {
		cur := heap.Pop(h).(State)
		key := cur.Node + "|" + cur.PrevEdge
		if v, ok := best[key]; ok && v < cur.Cost-1e-9 {
			continue
		}
		if cur.Node == to {
			goal = &cur
			break
		}
		for _, e := range adj[cur.Node] {
			if c.Blocked[e.ID] {
				continue
			}
			bad := false
			for _, nt := range c.NoTurn {
				if nt[0] == cur.PrevEdge && nt[1] == e.ID {
					bad = true
				}
			}
			if bad {
				continue
			}
			step := e.TimeS
			if !byTime {
				step = e.LenM
			}
			ns := State{Node: e.To, PrevEdge: e.ID, Cost: cur.Cost + step, Path: append(append([]PubEdge{}, cur.Path...), e)}
			key2 := ns.Node + "|" + ns.PrevEdge
			if v, ok := best[key2]; !ok || ns.Cost < v-1e-9 {
				best[key2] = ns.Cost
				heap.Push(h, ns)
			}
		}
	}
	if goal == nil {
		return Result{}, false
	}
	res := Result{Edges: goal.Path, Cost: goal.Cost}
	for _, e := range goal.Path {
		res.Dist += e.LenM
	}
	return res, true
}

func (r Result) pathStr() string {
	s := ""
	for i, e := range r.Edges {
		if i > 0 {
			s += " → "
		}
		s += e.Name + "(" + e.ID + ")"
	}
	return s
}

func main() {
	nodes := map[string]Node{
		"n1": {"n1", 39.9900, 116.4700}, "n2": {"n2", 39.9900, 116.4780}, "n3": {"n3", 39.9900, 116.4900},
		"n4": {"n4", 39.9950, 116.4700}, "n5": {"n5", 39.9950, 116.4780}, "n6": {"n6", 39.9950, 116.4920},
		"n7": {"n7", 40.0000, 116.4700}, "n8": {"n8", 40.0000, 116.4780}, "n9": {"n9", 40.0000, 116.4920},
	}
	edges := []Edge{
		{"e1", "n1", "n2", "西长安街", 50, false}, {"e2", "n2", "n3", "东长安街", 30, false},
		{"e3", "n4", "n5", "建国门大街西", 50, false}, {"e4", "n5", "n6", "建国门大街东", 50, false},
		{"e5", "n7", "n8", "朝阳北路西", 40, false}, {"e6", "n8", "n9", "朝阳北路东", 40, false},
		{"e7", "n1", "n4", "西二环南", 60, false}, {"e8", "n4", "n7", "西二环北", 60, false},
		{"e9", "n2", "n5", "中轴(单行北)", 30, true}, {"e10", "n5", "n8", "中轴北", 40, false},
		{"e11", "n3", "n6", "东三环", 60, false}, {"e12", "n6", "n9", "东三环北", 60, false},
	}
	adj := map[string][]PubEdge{}
	byID := map[string]PubEdge{}
	for _, e := range edges {
		a, b := nodes[e.From], nodes[e.To]
		lenM := distM(a.Lat, a.Lng, b.Lat, b.Lng)
		pe := PubEdge{Edge: e, LenM: lenM, TimeS: lenM / (e.SpeedKMH / 3.6)}
		byID[e.ID] = pe
		adj[e.From] = append(adj[e.From], pe)
		if !e.OneWay {
			rev := pe
			rev.From, rev.To = e.To, e.From
			adj[e.To] = append(adj[e.To], rev)
		}
	}
	fmt.Println("== 路网：9 个路口，12 条路段（e9 中轴单行北向）==")
	for _, e := range edges {
		pe := byID[e.ID]
		ow := ""
		if e.OneWay {
			ow = " [单行]"
		}
		fmt.Printf("%-4s %s→%s %-8s 长=%6.1fm 速=%2.0fkm/h 时=%5.1fs%s\n",
			e.ID, e.From, e.To, e.Name, pe.LenM, e.SpeedKMH, pe.TimeS, ow)
	}

	fmt.Println("\n== 1) 无禁行·最快（按时间）n2 → n6 ==")
	r1, _ := route(nodes, adj, "n2", "n6", Constraint{}, true)
	fmt.Printf("路径：%s\n距离=%.1fm 用时=%.1fs\n", r1.pathStr(), r1.Dist, r1.Cost)

	fmt.Println("\n== 2) 最短距离（按距离）n2 → n6 ==")
	rd, _ := route(nodes, adj, "n2", "n6", Constraint{}, false)
	fmt.Printf("路径：%s\n距离=%.1fm 用时=%.1fs\n", rd.pathStr(), rd.Dist, rd.Cost)

	c := Constraint{NoTurn: [][2]string{{"e9", "e4"}}, Blocked: map[string]bool{}}
	fmt.Println("\n== 3) 加禁行：中轴北行(e9)到 n5 禁止右转(e4)，最快路线 ==")
	r2, _ := route(nodes, adj, "n2", "n6", c, true)
	fmt.Printf("路径：%s\n距离=%.1fm 用时=%.1fs\n", r2.pathStr(), r2.Dist, r2.Cost)

	c2 := Constraint{NoTurn: c.NoTurn, Blocked: map[string]bool{"e11": true}}
	fmt.Println("\n== 4) 禁行 + 封路 e11（东三环塌方），重新规划 ==")
	r3, ok := route(nodes, adj, "n2", "n6", c2, true)
	if ok {
		fmt.Printf("路径：%s\n距离=%.1fm 用时=%.1fs\n", r3.pathStr(), r3.Dist, r3.Cost)
	} else {
		fmt.Println("无可用路径")
	}

	fmt.Println("\n== 5) 全部封死（再封 e10）：应报告无路径而不是死循环 ==")
	c3 := Constraint{NoTurn: c.NoTurn, Blocked: map[string]bool{"e11": true, "e10": true, "e4": true, "e12": true, "e1": true}}
	_, ok3 := route(nodes, adj, "n2", "n6", c3, true)
	fmt.Printf("有路径=%v\n", ok3)

	fmt.Println("\n== 6) 导航指令（route 4） ==")
	prevNode := "n2"
	var prevBearing float64
	for i, e := range r3.Edges {
		a, b := nodes[e.From], nodes[e.To]
		brg := bearing(a.Lat, a.Lng, b.Lat, b.Lng)
		if i == 0 {
			fmt.Printf("① 从 %s 沿 %s 向%s行驶 %.0f m（%.0f s）\n", e.From, e.Name, dirName(brg), e.LenM, e.TimeS)
		} else {
			fmt.Printf("② 在 %s %s进入 %s，向%s行驶 %.0f m（%.0f s）\n", e.From, turnName(prevBearing, brg), e.Name, dirName(brg), e.LenM, e.TimeS)
		}
		prevBearing = brg
		prevNode = e.To
	}
	fmt.Printf("③ 到达 %s，总里程 %.0f m，预计 %.0f s\n", prevNode, r3.Dist, r3.Cost)
}
