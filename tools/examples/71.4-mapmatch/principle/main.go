// 71.4 增补：地图匹配与轨迹纠偏 —— 原理版
// 1) 3x3 路网（12 条路段），跑一条带漂移/跳点/停留的合成轨迹
// 2) 速度尖峰剔除跳点 → 逐点最近路段投影 vs Viterbi（连续性切换惩罚）
// 3) 停留识别（R=30m，最短 60s）
package main

import (
	"fmt"
	"math"
)

type pt struct {
	lat, lng, ts float64
}

type edge struct {
	id, name string
	a, b     pt
	lenM     float64
}

const mPerDegLat = 111320.0

func mPerDegLng(lat float64) float64 { return 111320.0 * math.Cos(lat*math.Pi/180) }

func distM(a, b pt) float64 {
	dy := (b.lat - a.lat) * mPerDegLat
	dx := (b.lng - a.lng) * mPerDegLng((a.lat+b.lat)/2)
	return math.Hypot(dx, dy)
}

type proj struct {
	edgeID   string
	lat, lng float64
	offsetM  float64
	alongM   float64
}

func project(p pt, e edge) proj {
	kx := mPerDegLng(p.lat)
	ax, ay := e.a.lng*kx, e.a.lat*mPerDegLat
	bx, by := e.b.lng*kx, e.b.lat*mPerDegLat
	px, py := p.lng*kx, p.lat*mPerDegLat
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	t = math.Max(0, math.Min(1, t))
	sx, sy := ax+t*dx, ay+t*dy
	off := math.Hypot(px-sx, py-sy)
	return proj{e.id, sy / mPerDegLat, sx / kx, off, t * e.lenM}
}

func makeEdges() []edge {
	n := map[string]pt{
		"n11": {39.990, 116.470, 0}, "n12": {39.990, 116.480, 0}, "n13": {39.990, 116.490, 0},
		"n21": {39.995, 116.470, 0}, "n22": {39.995, 116.480, 0}, "n23": {39.995, 116.490, 0},
		"n31": {40.000, 116.470, 0}, "n32": {40.000, 116.480, 0}, "n33": {40.000, 116.490, 0},
	}
	defs := [][3]string{
		{"h1w", "南街西段", "n11:n12"}, {"h1m", "南街东段", "n12:n13"},
		{"h2w", "中街西段", "n21:n22"}, {"h2m", "中街东段", "n22:n23"},
		{"h3w", "北街西段", "n31:n32"}, {"h3m", "北街东段", "n32:n33"},
		{"v1b", "西一路南段", "n11:n21"}, {"v1m", "西一路北段", "n21:n31"},
		{"v2b", "中一路南段", "n12:n22"}, {"v2m", "中一路北段", "n22:n32"},
		{"v3b", "东三环南段", "n13:n23"}, {"v3m", "东三环北段", "n23:n33"},
	}
	edges := make([]edge, 0, len(defs))
	for _, d := range defs {
		var aKey, bKey string
		fmt.Sscanf(d[2], "%3s:%3s", &aKey, &bKey)
		a, b := n[aKey], n[bKey]
		edges = append(edges, edge{id: d[0], name: d[1], a: a, b: b, lenM: distM(a, b)})
	}
	return edges
}

func adjacent(e1, e2 edge) bool {
	if e1.id == e2.id {
		return true
	}
	same := func(p, q pt) bool { return math.Abs(p.lat-q.lat) < 1e-9 && math.Abs(p.lng-q.lng) < 1e-9 }
	return same(e1.a, e2.a) || same(e1.a, e2.b) || same(e1.b, e2.a) || same(e1.b, e2.b)
}

// 合成轨迹：n11→n12→n13→n23→n33（h1w, h1m, v3b, v3m）
func genTrace(edges []edge) (trace []pt, truth []string) {
	route := []string{"h1w", "h1m", "v3b", "v3m"}
	byID := map[string]edge{}
	for _, e := range edges {
		byID[e.id] = e
	}
	total := 0.0
	for _, id := range route {
		total += byID[id].lenM
	}
	nMove := 18
	ts := 1000.0
	for i := 0; i < nMove; i++ {
		s := total * float64(i) / float64(nMove-1)
		acc := 0.0
		for _, id := range route {
			e := byID[id]
			if s <= acc+e.lenM || id == route[len(route)-1] {
				t := (s - acc) / e.lenM
				t = math.Max(0, math.Min(1, t))
				lat := e.a.lat + t*(e.b.lat-e.a.lat)
				lng := e.a.lng + t*(e.b.lng-e.a.lng)
				// 确定性「噪声」：垂直方向 ±22m 漂移
				off := 22 * math.Sin(float64(i)*1.7)
				if e.a.lat == e.b.lat {
					lat += off / mPerDegLat
				} else {
					lng += off / mPerDegLng(lat)
				}
				// 第 8 个点：北漂 300m，逐点最近会跳到中街（h2m）
				if i == 8 {
					lat += 300 / mPerDegLat
				}
				// 第 12 个点：西跳 500m 的 GPS 跳点
				if i == 12 {
					lng -= 500 / mPerDegLng(lat)
				}
				trace = append(trace, pt{lat, lng, ts})
				truth = append(truth, id)
				break
			}
			acc += e.lenM
		}
		ts += 10
	}
	// 到达后静止 120s，13 个点，±8m 抖动
	end := pt{40.000, 116.490, 0}
	for j := 0; j < 13; j++ {
		lat := end.lat + 8*math.Sin(float64(j)*2.1)/mPerDegLat
		lng := end.lng + 8*math.Cos(float64(j)*1.3)/mPerDegLng(end.lat)
		trace = append(trace, pt{lat, lng, ts})
		truth = append(truth, "stay")
		ts += 10
	}
	return
}

func main() {
	edges := makeEdges()
	fmt.Println("=== 0) 路网：3x3 路口，12 条路段 ===")
	for _, e := range edges {
		fmt.Printf("%-4s %-10s 长=%6.1fm\n", e.id, e.name, e.lenM)
	}
	trace, truth := genTrace(edges)
	nMove := 18
	moveEval := 17 // 第 18 个点落在终点路口（v3m 与 h3m 共享端点），不参与对错判定
	fmt.Printf("轨迹点数=%d（移动 18 点 ts 1000–1170，静止 13 点 ts 1180–1300）\n", len(trace))

	// 1) 速度尖峰剔除：一个点左右两段都超 150 km/h 才是跳点（单侧超速只是急加速/漂移）
	fmt.Println("\n=== 1) 跳点剔除：前后两段速度都 >150 km/h 才判为速度尖峰 ===")
	spike := make([]bool, len(trace))
	for i := 1; i < nMove-1; i++ {
		v1 := distM(trace[i-1], trace[i]) / (trace[i].ts - trace[i-1].ts) * 3.6
		v2 := distM(trace[i], trace[i+1]) / (trace[i+1].ts - trace[i].ts) * 3.6
		if v1 > 150 && v2 > 150 {
			spike[i] = true
			fmt.Printf("  i=%-2d ts=%.0f 入速=%.1f km/h 出速=%.1f km/h → 判为跳点并剔除\n", i, trace[i].ts, v1, v2)
		}
	}
	spikes := 0
	for i := 0; i < nMove; i++ {
		if spike[i] {
			spikes++
		}
	}
	fmt.Printf("识别跳点=%d 个；剔点后移动段 %d 点参与匹配\n", spikes, nMove-spikes)

	var mv []int
	for i := 0; i < nMove; i++ {
		if !spike[i] {
			mv = append(mv, i)
		}
	}

	// 2) 逐点最近投影
	fmt.Println("\n=== 2) 逐点最近路段投影 vs 真值 ===")
	fmt.Printf("%-3s %-6s %-5s %-5s %-7s %s\n", "i", "ts", "真值", "最近", "偏移m", "结果")
	naiveOK, evalN := 0, 0
	for _, i := range mv {
		p := trace[i]
		best := proj{offsetM: 1e18}
		for _, e := range edges {
			pr := project(p, e)
			if pr.offsetM < best.offsetM {
				best = pr
			}
		}
		res := "对"
		ok := best.edgeID == truth[i]
		if !ok {
			res = "错→" + best.edgeID
		}
		if i < moveEval {
			evalN++
			if ok {
				naiveOK++
			}
		}
		if i <= 18 {
			fmt.Printf("%-3d %-6.0f %-5s %-5s %7.1f %s\n", i, p.ts, truth[i], best.edgeID, best.offsetM, res)
		}
	}
	fmt.Printf("移动段（不含终点路口）逐点最近正确：%d/%d（%.1f%%）\n", naiveOK, evalN, float64(naiveOK)*100/float64(evalN))

	// 3) Viterbi：候选=最近 3 条路段；发射代价=偏移，切换代价=邻接 80m / 非邻接 1500m
	fmt.Println("\n=== 3) Viterbi 地图匹配（候选=最近3条，切换惩罚：邻接 80m / 非邻接 1500m）===")
	const K = 3
	const adjPenalty = 80.0
	const jumpPenalty = 1500.0
	edgeByID := map[string]edge{}
	for _, e := range edges {
		edgeByID[e.id] = e
	}
	cands := make([][]proj, len(mv))
	for mi, idx := range mv {
		var ps []proj
		for _, e := range edges {
			ps = append(ps, project(trace[idx], e))
		}
		for a := 0; a < len(ps); a++ {
			for b := a + 1; b < len(ps); b++ {
				if ps[b].offsetM < ps[a].offsetM {
					ps[a], ps[b] = ps[b], ps[a]
				}
			}
		}
		if len(ps) > K {
			ps = ps[:K]
		}
		cands[mi] = ps
	}
	dp := make([][]float64, len(mv))
	back := make([][]int, len(mv))
	for i := range mv {
		dp[i] = make([]float64, len(cands[i]))
		back[i] = make([]int, len(cands[i]))
		for k := range cands[i] {
			dp[i][k] = 1e18
		}
	}
	for k, c := range cands[0] {
		dp[0][k] = c.offsetM
	}
	for i := 1; i < len(mv); i++ {
		for k, c := range cands[i] {
			e2 := edgeByID[c.edgeID]
			for pk, pc := range cands[i-1] {
				if dp[i-1][pk] >= 1e18 {
					continue
				}
				pen := 0.0
				if pc.edgeID != c.edgeID {
					if adjacent(edgeByID[pc.edgeID], e2) {
						pen = adjPenalty
					} else {
						pen = jumpPenalty
					}
				}
				val := dp[i-1][pk] + pen + c.offsetM
				if val < dp[i][k] {
					dp[i][k] = val
					back[i][k] = pk
				}
			}
		}
	}
	bestK := 0
	for k := range cands[len(mv)-1] {
		if dp[len(mv)-1][k] < dp[len(mv)-1][bestK] {
			bestK = k
		}
	}
	path := make([]int, len(mv))
	path[len(mv)-1] = bestK
	for i := len(mv) - 1; i > 0; i-- {
		path[i-1] = back[i][path[i]]
	}
	viterbiOK := 0
	fmt.Println("关键点匹配结果（8=北漂300m 歧义点；12=西跳500m 跳点已在第 1 步剔除）：")
	for mi, idx := range mv {
		vid := cands[mi][path[mi]].edgeID
		if idx < moveEval && vid == truth[idx] {
			viterbiOK++
		}
		if idx == 8 || idx == 11 || idx == 13 || idx == 14 {
			fmt.Printf("  i=%-2d 真值=%-4s 最近=%-4s Viterbi=%-4s（偏移 %.1f m，累计代价 %.1f）\n",
				idx, truth[idx], cands[mi][0].edgeID, vid, cands[mi][path[mi]].offsetM, dp[mi][path[mi]])
		}
	}
	fmt.Printf("Viterbi 移动段（不含终点路口）正确：%d/%d（%.1f%%）\n", viterbiOK, evalN, float64(viterbiOK)*100/float64(evalN))
	fmt.Print("Viterbi 道路序列：")
	var seq []string
	for mi := range mv {
		id := cands[mi][path[mi]].edgeID
		if len(seq) == 0 || seq[len(seq)-1] != id {
			seq = append(seq, id)
		}
	}
	for i, id := range seq {
		if i > 0 {
			fmt.Print(" → ")
		}
		fmt.Print(id)
	}
	fmt.Println()

	// 4) 停留识别
	fmt.Println("\n=== 4) 停留识别（R=30m，最短 60s） ===")
	rawMove, stayJitter := 0.0, 0.0
	for i := 1; i < len(trace); i++ {
		if i < nMove {
			rawMove += distM(trace[i-1], trace[i])
		} else {
			stayJitter += distM(trace[i-1], trace[i])
		}
	}
	fmt.Printf("移动段原始点间累加（含跳点）=%.1f m；静止 120s 的相邻点抖动累加=%.1f m（真值 0）\n", rawMove, stayJitter)
	start := nMove
	anchor := trace[start]
	end := start
	for i := start + 1; i < len(trace); i++ {
		if distM(anchor, trace[i]) <= 30 {
			end = i
		} else {
			break
		}
	}
	dur := trace[end].ts - trace[start].ts
	fmt.Printf("识别到停留：start_ts=%.0f end_ts=%.0f 时长=%.0fs 锚点=(%.6f,%.6f) 判据 R=30m 覆盖 %d 点\n",
		trace[start].ts, trace[end].ts, dur, anchor.lat, anchor.lng, end-start+1)
	fmt.Printf("结论：逐点最近匹配被 300m 漂移带偏（%d/%d）；先剔跳点 + 连续性 Viterbi %d/%d 还原真实道路；停留识别把 120s 抖动圈成一次停留，里程不再虚增。\n",
		naiveOK, evalN, viterbiOK, evalN)
}
