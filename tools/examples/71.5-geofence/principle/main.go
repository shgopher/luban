// 71.5 电子围栏与地理围栏：原理版（纯标准库）
// 跑法：go run .
// 五步：判断点是否在圆/多边形内 → 滞回缓冲 → 连续命中去抖 → 停留计时 → 迟到/重复点保护。
package main

import (
	"encoding/json"
	"fmt"
	"math"
)

type Pt struct {
	TS       int64
	Lat, Lng float64
}

type Fence struct {
	ID        string
	Kind      string  // circle | polygon
	Lat, Lng  float64 // 圆心
	RadiusM   float64
	BufferM   float64      // 滞回：离开要比半径多走这么多米
	Ring      [][2]float64 // polygon: [lng,lat] 顶点
	MinDwellS int64
	DebounceN int
}

type State struct {
	Inside      bool
	Streak      int
	InsideSince int64
	DwellFired  bool
	LastTS      int64
}

type Event struct {
	Kind   string // enter | dwell | leave
	Fence  string
	TS     int64
	Detail string
}

func distM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

// 射线法：从待判点向右发射一条水平射线，数它穿过多边形几条边，奇数在内、偶数在外。
func inPolygon(lat, lng float64, ring [][2]float64) bool {
	inside := false
	n := len(ring)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if ((yi > lat) != (yj > lat)) &&
			(lng < (xj-xi)*(lat-yi)/(yj-yi)+xi) {
			inside = !inside
		}
	}
	return inside
}

// 一台设备对一个围栏的一步状态演进：返回本步产生的事件与是否被去抖/重复/迟到拦下。
func step(f Fence, st *State, p Pt, seen map[int64]bool) (ev *Event, note string) {
	if _, dup := seen[p.TS]; dup {
		return nil, "重复点（同 ts 已处理）忽略"
	}
	seen[p.TS] = true
	if p.TS <= st.LastTS {
		return nil, "迟到点（ts 早于 last_ts）忽略"
	}
	st.LastTS = p.TS

	in := false
	if f.Kind == "circle" {
		d := distM(p.Lat, p.Lng, f.Lat, f.Lng)
		// 滞回：已经在围栏里时，要超过 半径+Buffer 才算「确定离开」
		if st.Inside {
			in = d <= f.RadiusM+f.BufferM
		} else {
			in = d <= f.RadiusM
		}
	} else {
		in = inPolygon(p.Lat, p.Lng, f.Ring)
	}

	if in != st.Inside {
		st.Streak++
		if st.Streak >= f.DebounceN {
			st.Inside = in
			st.Streak = 0
			if in {
				st.InsideSince = p.TS
				st.DwellFired = false
				return &Event{Kind: "enter", Fence: f.ID, TS: p.TS, Detail: fmt.Sprintf("连续 %d 点确认", f.DebounceN)}, ""
			}
			st.InsideSince = 0
			st.DwellFired = false
			return &Event{Kind: "leave", Fence: f.ID, TS: p.TS, Detail: fmt.Sprintf("连续 %d 点确认离开", f.DebounceN)}, ""
		}
		return nil, fmt.Sprintf("边界抖动：方向变化第 %d/%d 点，暂不切换", st.Streak, f.DebounceN)
	}
	st.Streak = 0
	if st.Inside && !st.DwellFired && p.TS-st.InsideSince >= f.MinDwellS {
		st.DwellFired = true
		return &Event{Kind: "dwell", Fence: f.ID, TS: p.TS, Detail: fmt.Sprintf("已在栏内 %d 秒", p.TS-st.InsideSince)}, ""
	}
	return nil, ""
}

func main() {
	fences := []Fence{
		{ID: "C1-门店200m", Kind: "circle", Lat: 39.996794, Lng: 116.481050,
			RadiusM: 200, BufferM: 20, MinDwellS: 30, DebounceN: 2},
		{ID: "P1-园区", Kind: "polygon",
			Ring:      [][2]float64{{116.4810, 39.9985}, {116.4820, 39.9985}, {116.4820, 39.9995}, {116.4810, 39.9995}},
			MinDwellS: 30, DebounceN: 2},
	}
	// 轨迹：ts 秒；先绕 C1，再进 P1；中间混入重复点与迟到点
	track := []Pt{
		{0, 39.996794, 116.477533},   // 圆心以西 300 m：外
		{10, 39.996794, 116.481050},  // 圆心：内（连续第 1 点）
		{20, 39.996794, 116.481050},  // 内（第 2 点）→ enter
		{55, 39.996794, 116.481050},  // 已停留 35 s → dwell
		{65, 39.996794, 116.483511},  // 圆心以东 210 m：在 20 m 缓冲内 → 仍算在内
		{75, 39.996794, 116.483745},  // 以东 230 m：超出缓冲，第 1 点
		{85, 39.996794, 116.483745},  // 第 2 点 → leave
		{85, 39.996794, 116.483745},  // 重复点 → 忽略
		{90, 39.999000, 116.481500},  // 进 P1（第 1 点）
		{100, 39.999000, 116.481500}, // 第 2 点 → enter
		{140, 39.999000, 116.481500}, // 40 s → dwell
		{150, 39.999000, 116.481500}, // 仍在内，不再重复 dwell
		{70, 39.999000, 116.481500},  // 迟到点：ts=70 < 150 → 忽略
		{160, 40.001000, 116.481500}, // P1 以北约 167 m、C1 以北约 470 m：外（第 1 点）
		{170, 40.001000, 116.481500}, // 第 2 点 → leave
	}

	states := map[string]*State{}
	seen := map[string]map[int64]bool{}
	var events []Event
	fmt.Println("== 逐点处理（设备 d1）==")
	for i, p := range track {
		for _, f := range fences {
			key := f.ID
			if states[key] == nil {
				states[key] = &State{LastTS: -1}
				seen[key] = map[int64]bool{}
			}
			ev, note := step(f, states[key], p, seen[key])
			if ev != nil {
				events = append(events, *ev)
				fmt.Printf("pt%02d ts=%3d %-11s → EVENT %-5s %s（%s）\n", i+1, p.TS, f.ID, ev.Kind, ev.Kind, ev.Detail)
			} else if note != "" {
				fmt.Printf("pt%02d ts=%3d %-11s → %s\n", i+1, p.TS, f.ID, note)
			}
		}
	}
	fmt.Println("\n== 事件流水（按产生顺序）==")
	for _, e := range events {
		fmt.Printf("%-5s %-11s ts=%3d %s\n", e.Kind, e.Fence, e.TS, e.Detail)
	}
	fmt.Println("\n== 最终状态 ==")
	for _, f := range fences {
		st := states[f.ID]
		fmt.Printf("%-11s inside=%v dwellFired=%v last_ts=%d\n", f.ID, st.Inside, st.DwellFired, st.LastTS)
	}
	fmt.Println("\n== 汇总 ==")
	cnt := map[string]int{}
	for _, e := range events {
		cnt[e.Kind]++
	}
	fmt.Printf("enter=%d dwell=%d leave=%d 共 %d 条事件（输入 %d 点 × %d 围栏）\n",
		cnt["enter"], cnt["dwell"], cnt["leave"], len(events), len(track), len(fences))

	// 导出事件供正文对照（JSON 一行）
	b, _ := json.Marshal(events)
	fmt.Printf("events.json=%s\n", b)
}
