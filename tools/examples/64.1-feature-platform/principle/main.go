package main

import (
	"fmt"
	"sort"
	"time"
)

// Feat 是一条历史特征记录：某个用户在某天发生了一次等级变化，
// 但这条记录要到 AvailDay 才真正能被下游读到（上游 ETL 产出有延迟）。
type Feat struct {
	User     string
	Level    string
	EventDay int // 事件时间：这件事业务上发生在第几天
	AvailDay int // 可用时点：这个值最早第几天能被读到
}

type Label struct {
	User  string
	Day   int
	Churn bool
}

var base = time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC)

func dateOf(day int) string { return base.AddDate(0, 0, day).Format("2006-01-02") }

var feats = []Feat{
	{"u1", "basic", 10, 10},
	{"u1", "gold", 90, 105}, // 事件在第 90 天，但第 105 天才产出：训练集 day100 不能用
	{"u2", "silver", 20, 20},
	{"u2", "platinum", 90, 90},
	{"u3", "basic", 130, 130},
	{"u4", "gold", 80, 80},
	{"u5", "basic", 5, 5},
	{"u5", "gold", 50, 50},
	{"u5", "platinum", 150, 150},
}

var labels = []Label{
	{"u1", 100, true}, {"u2", 100, false}, {"u3", 100, true},
	{"u4", 100, true}, {"u5", 100, false},
}

// latest 不看时间，直接取表里事件时间最大的一条：错，会看到未来。
func latest(user string) (Feat, bool) {
	var best Feat
	found := false
	for _, f := range feats {
		if f.User == user && (!found || f.EventDay > best.EventDay) {
			best, found = f, true
		}
	}
	return best, found
}

// eventCut 只按事件时间截断：仍会漏掉「事件在过去、产出在未来」的迟到数据。
func eventCut(user string, day int) (Feat, bool) {
	var best Feat
	found := false
	for _, f := range feats {
		if f.User == user && f.EventDay <= day && (!found || f.EventDay > best.EventDay) {
			best, found = f, true
		}
	}
	return best, found
}

// asOf 同时要求事件时间和可用时点都不晚于 day：point-in-time 正确。
func asOf(user string, day int) (Feat, bool) {
	var best Feat
	found := false
	for _, f := range feats {
		if f.User == user && f.EventDay <= day && f.AvailDay <= day &&
			(!found || f.AvailDay > best.AvailDay) {
			best, found = f, true
		}
	}
	return best, found
}

func show(f Feat, ok bool) string {
	if !ok {
		return "none"
	}
	return fmt.Sprintf("%s@%d", f.Level, f.EventDay)
}

func labelOf(u string) bool {
	for _, l := range labels {
		if l.User == u {
			return l.Churn
		}
	}
	return false
}

func main() {
	users := []string{"u1", "u2", "u3", "u4", "u5"}
	sort.Strings(users)

	fmt.Printf("=== 训练集构造：label_time = %s（第 100 天）===\n", dateOf(100))
	fmt.Printf("%-4s %-10s %-6s %-12s %-12s %-12s %-6s %s\n",
		"user", "label", "churn", "latest", "event<=100", "as-of", "leakL", "leakE")
	leakL, leakE := 0, 0
	for _, u := range users {
		l, lok := latest(u)
		e, eok := eventCut(u, 100)
		a, aok := asOf(u, 100)
		ls, es, as := show(l, lok), show(e, eok), show(a, aok)
		// 正确的参照值是 as-of（事件时间与可用时点都截断）；与它不同就算穿越。
		lLeak, eLeak := ls != as, es != as
		if lLeak {
			leakL++
		}
		if eLeak {
			leakE++
		}
		fmt.Printf("%-4s %-10s %-6v %-12s %-12s %-12s %-6v %v\n",
			u, dateOf(100), labelOf(u), ls, es, as, lLeak, eLeak)
	}
	fmt.Printf("穿越样本：latest %d/5（%.0f%%），event<=100 %d/5（%.0f%%），as-of 0/5\n",
		leakL, float64(leakL)/5*100, leakE, float64(leakE)/5*100)

	fmt.Printf("\n=== 在线服务：serving_time = %s（第 110 天）===\n", dateOf(110))
	fmt.Printf("%-4s %-12s %-12s %-8s %-8s %s\n", "user", "train@100", "online@110", "replay", "cross", "note")
	replayMatch, crossMatch := 0, 0
	for _, u := range users {
		t, tok := asOf(u, 100)
		o, ook := asOf(u, 110)
		r, rok := asOf(u, 110) // 离线按线上时间点重放：同一函数、同一时间
		ts, os, rs := show(t, tok), show(o, ook), show(r, rok)
		replay := rs == os
		cross := ts == os
		if replay {
			replayMatch++
		}
		if cross {
			crossMatch++
		}
		note := "一致"
		if !cross {
			note = "时间推进导致变化（非穿越）"
		}
		fmt.Printf("%-4s %-12s %-12s %-8v %-8v %s\n", u, ts, os, replay, cross, note)
	}
	fmt.Printf("离线按 serving_time 重放一致 %d/5；跨时刻直接比对一致 %d/5\n", replayMatch, crossMatch)
	fmt.Println("\n结论：训练按 label_time 做 as-of（event_time 与 available_at 都截断）；")
	fmt.Println("线上按 serving_time 取最新；验收时用同一时间点重放，而不是拿 100 天前的训练值对 110 天的线上值。")
}
