// 69.7 告警规则、去重抑制与处置闭环：原理版（纯 Go 标准库）。
// 15 个时间片，9 台设备挂在 3 个网关下。逐片评估三条规则（阈值 / 组合 / 网关离线），
// 再走一遍去重、抑制、风暴合批、确认 / 关闭 / 复盘。
package main

import (
	"fmt"
	"sort"
	"strings"
)

type Device struct {
	ID  string
	GW  string
	Bat int
}

type Reading struct {
	Temp float64
	Bat  int
	Up   map[string]int // 网关是否在线，缺省 1
}

type Alert struct {
	ID           string
	Rule         string
	Target       string // 设备号或网关号
	GW           string
	State        string // firing / resolved / closed
	FiredTick    int
	ResolvedTick int
	ClosedTick   int
	AckBy        string
	AckTick      int
	InhibitedBy  string
	Notified     bool
	NotifyCount  int
	FiringEvals  int // 规则连续命中的评估次数（含被去重 / 抑制的）
}

var (
	devices = []Device{
		{"s-01", "gw-01", 50}, {"s-02", "gw-01", 15}, {"s-06", "gw-01", 80},
		{"s-03", "gw-02", 90}, {"s-04", "gw-02", 90},
		{"s-05", "gw-03", 90}, {"s-07", "gw-03", 90}, {"s-08", "gw-03", 90}, {"s-09", "gw-03", 90},
	}
	devByID = map[string]Device{}
)

type Engine struct {
	alerts      []*Alert
	byKey       map[string]*Alert // rule/target -> 当前未关闭的告警（去重键）
	starts      map[string]int    // 连续命中计数：rule/target
	notifs      []string
	duplicates  int
	inhibitedN  int
	stormSaved  int
	rejectedOps int
}

func newEngine() *Engine {
	return &Engine{byKey: map[string]*Alert{}, starts: map[string]int{}}
}

func (e *Engine) consecutive(key string, cond bool) int {
	if cond {
		e.starts[key]++
	} else {
		e.starts[key] = 0
	}
	return e.starts[key]
}

func (e *Engine) notify(tick int, text string) {
	e.notifs = append(e.notifs, fmt.Sprintf("t%02d 通知: %s", tick, text))
}

// fire 处理一条新告警：先看抑制，再看是否构成风暴（同片新告警 > 3 条时合批）。
func (e *Engine) fire(tick int, rule, target, gw string, newFirings *[]*Alert, gatewayDown map[string]bool) *Alert {
	key := rule + "/" + target
	a := &Alert{ID: fmt.Sprintf("A%02d", len(e.alerts)+1), Rule: rule, Target: target, GW: gw, State: "firing", FiredTick: tick}
	if rule != "GatewayDown" && gatewayDown[gw] {
		a.InhibitedBy = "GatewayDown/" + gw
	}
	e.alerts = append(e.alerts, a)
	e.byKey[key] = a
	if a.InhibitedBy != "" {
		e.inhibitedN++
		fmt.Printf("  t%02d [抑制] %s %s/%s 被 %s 抑制，不通知\n", tick, a.ID, rule, target, a.InhibitedBy)
		return a
	}
	*newFirings = append(*newFirings, a)
	return a
}

func (e *Engine) flushNew(tick int, newFirings []*Alert) {
	if len(newFirings) == 0 {
		return
	}
	if len(newFirings) > 3 {
		ids := make([]string, 0, len(newFirings))
		for _, a := range newFirings {
			ids = append(ids, a.ID+"("+a.Rule+"/"+a.Target+")")
			a.Notified = true
			a.NotifyCount++
		}
		e.stormSaved += len(newFirings) - 1
		msg := fmt.Sprintf("风暴合批 %d 条 → 1 条: %s", len(newFirings), strings.Join(ids, " "))
		e.notify(tick, msg)
		return
	}
	for _, a := range newFirings {
		a.Notified = true
		a.NotifyCount++
		e.notify(tick, fmt.Sprintf("%s %s/%s firing", a.ID, a.Rule, a.Target))
	}
}

func (e *Engine) resolve(tick int, rule, target string) {
	key := rule + "/" + target
	a, ok := e.byKey[key]
	if !ok || a.State != "firing" {
		return
	}
	a.State = "resolved"
	a.ResolvedTick = tick
	delete(e.byKey, key)
	fmt.Printf("  t%02d [恢复] %s %s/%s → resolved\n", tick, a.ID, rule, target)
	if a.Notified {
		a.NotifyCount++
		e.notify(tick, fmt.Sprintf("%s %s/%s resolved", a.ID, a.Rule, a.Target))
	}
}

func (e *Engine) ack(id string, tick int, by string) {
	for _, a := range e.alerts {
		if a.ID == id {
			if a.State == "closed" {
				e.rejectedOps++
				fmt.Printf("  t%02d [拒绝] 确认 %s 失败：已关闭\n", tick, id)
				return
			}
			a.AckBy = by
			a.AckTick = tick
			fmt.Printf("  t%02d [确认] %s 由 %s 确认（state 仍为 %s）\n", tick, id, by, a.State)
			return
		}
	}
	e.rejectedOps++
	fmt.Printf("  t%02d [拒绝] 确认 %s 失败：告警不存在\n", tick, id)
}

func (e *Engine) close(id string, tick int, note string) {
	for _, a := range e.alerts {
		if a.ID == id {
			if a.State != "resolved" {
				e.rejectedOps++
				fmt.Printf("  t%02d [拒绝] 关闭 %s 失败：当前 state=%s，必须 resolved 后才能关闭\n", tick, id, a.State)
				return
			}
			if a.AckBy == "" {
				e.rejectedOps++
				fmt.Printf("  t%02d [拒绝] 关闭 %s 失败：还没有人确认过\n", tick, id)
				return
			}
			a.State = "closed"
			a.ClosedTick = tick
			fmt.Printf("  t%02d [关闭] %s 已关闭（复盘：持续 %d 片，通知 %d 次，确认人 %s，备注 %s）\n",
				tick, id, a.ResolvedTick-a.FiredTick, a.NotifyCount, a.AckBy, note)
			return
		}
	}
	e.rejectedOps++
	fmt.Printf("  t%02d [拒绝] 关闭 %s 失败：告警不存在\n", tick, id)
}

func main() {
	for _, d := range devices {
		devByID[d.ID] = d
	}
	e := newEngine()

	// 15 个时间片（1 片 = 10 秒）：默认 30℃；每片只写偏离默认值的那部分
	temps := map[int]map[string]float64{
		1: {"s-01": 85}, 2: {"s-01": 86}, 3: {"s-01": 87}, 4: {"s-01": 88},
		5: {"s-01": 89, "s-02": 72}, 6: {"s-01": 90, "s-02": 73},
		7: {"s-01": 91, "s-02": 74, "s-06": 85}, 8: {"s-01": 92, "s-02": 75, "s-06": 86},
		9: {"s-01": 60, "s-02": 60, "s-06": 87}, 10: {"s-01": 60, "s-02": 60, "s-06": 88},
		11: {"s-05": 85, "s-07": 85, "s-08": 85, "s-09": 85},
		12: {"s-05": 86, "s-07": 86, "s-08": 86, "s-09": 86},
		13: {"s-05": 87, "s-07": 87, "s-08": 87, "s-09": 87},
		14: {}, 15: {},
	}
	bats := map[int]map[string]int{
		5: {"s-02": 15}, 6: {"s-02": 14}, 7: {"s-02": 13}, 8: {"s-02": 12}, 9: {"s-02": 50}, 10: {"s-02": 50},
	}
	gwDown := map[int]map[string]bool{
		7: {"gw-01": true}, 8: {"gw-01": true}, 9: {"gw-01": true},
	}

	fmt.Println("[69.7-alerts] 告警规则、去重抑制与处置闭环 · 原理版（纯 Go，15 个时间片）")
	fmt.Println("规则：HighTemp(温度>80 连续 3 片) / OverheatRisk(温度>70 且电量<20 连续 2 片) / GatewayDown(网关离线连续 2 片)")
	fmt.Println("策略：同指纹 firing 期间只通知一次（去重）；网关离线时抑制该网关下设备告警；同片新告警 >3 条合批为 1 条（风暴收敛）")
	fmt.Println()

	gatewayDown := map[string]bool{}
	for tick := 1; tick <= 15; tick++ {
		fmt.Printf("== t%02d ==\n", tick)
		// 1) 网关在线状态
		for _, gw := range []string{"gw-01", "gw-02", "gw-03"} {
			down := gwDown[tick][gw]
			if down {
				e.consecutive("GatewayDown/"+gw, true)
				if e.starts["GatewayDown/"+gw] == 2 {
					newFirings := []*Alert{}
					e.fire(tick, "GatewayDown", gw, gw, &newFirings, gatewayDown)
					e.flushNew(tick, newFirings)
					gatewayDown[gw] = true
					fmt.Printf("  t%02d [抑制] 网关 %s 离线，抑制其下所有设备告警的通知\n", tick, gw)
				}
			} else if gatewayDown[gw] {
				if e.consecutive("GatewayDown/"+gw, false) == 0 {
					e.resolve(tick, "GatewayDown", gw)
					gatewayDown[gw] = false
					fmt.Printf("  t%02d [解除抑制] 网关 %s 恢复\n", tick, gw)
				}
			}
		}

		newFirings := []*Alert{}
		ids := make([]string, 0, len(devices))
		for _, d := range devices {
			ids = append(ids, d.ID)
		}
		sort.Strings(ids)
		for _, id := range ids {
			d := devByID[id]
			temp := 30.0
			if v, ok := temps[tick][id]; ok {
				temp = v
			}
			bat := d.Bat
			if v, ok := bats[tick][id]; ok {
				bat = v
			}

			// HighTemp：>80 连续 3 片
			key := "HighTemp/" + id
			if a, ok := e.byKey[key]; ok && a.State == "firing" {
				if temp <= 80 {
					if e.consecutive(key+"#ok", true) >= 2 {
						e.resolve(tick, "HighTemp", id)
						e.starts[key+"#ok"] = 0
					}
				} else {
					e.starts[key+"#ok"] = 0
					a.FiringEvals++
					e.duplicates++ // 已在 firing，同指纹再评估只能算重复，不再通知
				}
			} else {
				n := e.consecutive(key, temp > 80)
				if n == 3 {
					a := e.fire(tick, "HighTemp", id, d.GW, &newFirings, gatewayDown)
					a.FiringEvals = 3
				}
			}

			// 组合规则 OverheatRisk：温度 >70 且 电量 <20 连续 2 片
			key2 := "OverheatRisk/" + id
			cond := temp > 70 && bat < 20
			if a, ok := e.byKey[key2]; ok && a.State == "firing" {
				if !cond {
					e.resolve(tick, "OverheatRisk", id)
				} else {
					a.FiringEvals++
					e.duplicates++
				}
			} else {
				n := e.consecutive(key2, cond)
				if n == 2 {
					a := e.fire(tick, "OverheatRisk", id, d.GW, &newFirings, gatewayDown)
					a.FiringEvals = 2
				}
			}
		}
		e.flushNew(tick, newFirings)

		// 抑制解除后：仍在 firing 且从未通知过的告警补发一次
		for _, a := range e.alerts {
			if a.State == "firing" && a.InhibitedBy != "" && !a.Notified && !gatewayDown[a.GW] {
				a.Notified = true
				a.NotifyCount++
				a.InhibitedBy = ""
				e.notify(tick, fmt.Sprintf("%s %s/%s firing（解除抑制后补发）", a.ID, a.Rule, a.Target))
			}
		}

		// 人工操作
		switch tick {
		case 4:
			e.ack("A01", 4, "老周")
		case 10:
			e.close("A04", 10, "提前关闭尝试")
		case 11:
			e.close("A01", 11, "已复测温度")
			e.close("A02", 11, "已复测温度与电量")
		case 12:
			e.ack("A05", 12, "阿敏")
		case 13:
			e.ack("A06", 13, "阿敏")
		}
	}

	fmt.Println("\n== 通知流水（真正发出去的）==")
	for _, n := range e.notifs {
		fmt.Println("  " + n)
	}
	fmt.Println("\n== 告警台账 ==")
	for _, a := range e.alerts {
		ack := "-"
		if a.AckBy != "" {
			ack = fmt.Sprintf("%s@t%02d", a.AckBy, a.AckTick)
		}
		res := "-"
		if a.ResolvedTick > 0 {
			res = fmt.Sprintf("t%02d", a.ResolvedTick)
		}
		fmt.Printf("  %s %-12s %-5s state=%-8s fired=t%02d resolved=%s ack=%s 通知=%d 命中评估=%d\n",
			a.ID, a.Rule, a.Target, a.State, a.FiredTick, res, ack, a.NotifyCount, a.FiringEvals)
	}
	fmt.Printf("\n== 汇总 ==\n  告警 %d 条；通知 %d 条（其中风暴合批 1 条，省掉 %d 条）；去重吞掉重复评估 %d 次；抑制 %d 次；人工操作被拒 %d 次\n",
		len(e.alerts), len(e.notifs), e.stormSaved, e.duplicates, e.inhibitedN, e.rejectedOps)
}
