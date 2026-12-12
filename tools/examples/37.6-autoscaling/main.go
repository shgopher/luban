package main

import (
	"fmt"
	"math"
)

const (
	targetCPU      = 0.60  // HPA 目标：单实例 CPU 60%
	decideStep     = 15.0  // 采集周期 = 决策周期 = 15s
	perInstanceQPS = 100.0 // 单实例在 100% CPU 下的处理能力
	baseLatency    = 20.0  // 单请求服务时间（ms），用于排队近似
	sloLatency     = 300.0 // SLO：< 300ms
	maxReplicas    = 40
	totalSeconds   = 900.0
)

// 流量：30s 起，10s 内 50 → 500 QPS；300s 时断崖回落到 50
func demandAt(t float64) float64 {
	switch {
	case t < 30:
		return 50
	case t < 40:
		return 50 + 450*(t-30)/10
	case t < 300:
		return 500
	default:
		return 50
	}
}

type scenario struct {
	name      string
	minR      int
	coldStart float64 // 拉镜像 + 进程启动 + 预热，合计秒数
	preScale  int     // 起始就位的副本数
}

type replica struct{ readyAt float64 }

type result struct {
	name, state                   string
	overloadSec, fail, served     float64
	viol, replicaSec              float64
	peak                          int
}

func simulate(s scenario, verbose bool) result {
	pods := make([]replica, 0, maxReplicas*2)
	for i := 0; i < s.preScale; i++ {
		pods = append(pods, replica{readyAt: 0})
	}
	readyCount := func(t float64) int {
		n := 0
		for _, p := range pods {
			if p.readyAt <= t {
				n++
			}
		}
		return n
	}

	res := result{name: s.name}
	lowSince, lastDown := -1.0, -1e9
	prevState := "正常"

	if verbose {
		fmt.Printf("\n=== %s ===\n", s.name)
		fmt.Printf("%5s %7s %5s %7s %10s %8s  %s\n",
			"t(s)", "需求QPS", "就绪", "启动中", "单实例CPU", "延迟ms", "状态")
	}

	for t := 0.0; t < totalSeconds; t++ {
		// 每 15s：读一次指标 → 算期望副本 → 执行扩缩
		if math.Mod(t, decideStep) == 0 {
			r := readyCount(t)
			cpu := 0.0
			if r > 0 {
				cpu = math.Min(1.0, demandAt(t)/(float64(r)*perInstanceQPS))
			}
			desired := s.minR
			if r > 0 {
				desired = int(math.Ceil(float64(r) * cpu / targetCPU))
			}
			if desired < s.minR {
				desired = s.minR
			}
			if desired > maxReplicas {
				desired = maxReplicas
			}

			total := len(pods)
			switch {
			case desired > total:
				allow := int(math.Max(4, float64(total))) // 与 k8s 的 Max 策略一致
				add := desired - total
				if add > allow {
					add = allow
				}
				for i := 0; i < add; i++ {
					pods = append(pods, replica{readyAt: t + s.coldStart})
				}
				lowSince = -1
			case desired < total:
				if lowSince < 0 {
					lowSince = t
				}
				if t-lowSince >= 300 && t-lastDown >= 60 {
					for i := len(pods) - 1; i >= 0; i-- {
						if pods[i].readyAt <= t {
							pods = append(pods[:i], pods[i+1:]...)
							lastDown = t
							break
						}
					}
				}
			default:
				lowSince = -1
			}
		}

		// 结算这一秒
		r := readyCount(t)
		capacity := float64(r) * perInstanceQPS
		d := demandAt(t)
		served := math.Min(d, capacity)
		over := d - served
		lat := 0.0
		if capacity > 0 {
			rho := math.Min(served/capacity, 0.98)
			lat = baseLatency / (1 - rho) // ρ→1 时排队爆炸
		}
		if over > 0.5 {
			res.overloadSec++
		}
		res.fail += over
		res.served += served
		if lat > sloLatency {
			res.viol += served
		}
		res.replicaSec += float64(len(pods))
		if len(pods) > res.peak {
			res.peak = len(pods)
		}

		state := "正常"
		switch {
		case over > 0.5:
			state = "过载"
		case lat > sloLatency:
			state = "排队超SLO"
		}
		if verbose && (math.Mod(t, 60) == 0 || state != prevState) {
			cpuNow := 0.0
			if r > 0 {
				cpuNow = math.Min(1.0, d/(float64(r)*perInstanceQPS))
			}
			fmt.Printf("%5.0f %7.0f %5d %7d %9.0f%% %8.0f  %s\n",
				t, d, r, len(pods)-r, cpuNow*100, lat, state)
		}
		prevState = state
	}
	return res
}

func main() {
	fmt.Println("HPA 控制回路：阶跃流量 50→500 QPS（10s 内），目标 CPU 60%，每实例 100 QPS")
	fmt.Println("冷启动 = 拉镜像+进程启动+预热；缩容走 300s 稳定窗口 + 每 60s 减 1 台")

	var rs []result
	for i, s := range []scenario{
		{"基线：min=2，冷启动 60s", 2, 60, 2},
		{"改法A：预热池，冷启动 5s", 2, 5, 2},
		{"改法B：预扩到 5 副本（按峰值 QPS 反算）", 5, 60, 5},
		{"补充：预扩到 9 副本（按 60% CPU 反算）", 9, 60, 9},
	} {
		rs = append(rs, simulate(s, i < 2))
	}

	fmt.Println("\n================ 横向对比（900s 窗口）================")
	fmt.Printf("%-40s %8s %9s %8s %9s %7s %8s\n",
		"场景", "超载秒", "失败请求", "失败率", "SLO违约率", "峰值", "副本·秒")
	for _, r := range rs {
		total := r.fail + r.served
		failPct, violPct := 0.0, 0.0
		if total > 0 {
			failPct = r.fail / total * 100
		}
		if r.served > 0 {
			violPct = r.viol / r.served * 100
		}
		fmt.Printf("%-40s %8.0f %9.0f %7.1f%% %8.1f%% %7d %8.0f\n",
			r.name, r.overloadSec, r.fail, failPct, violPct, r.peak, r.replicaSec)
	}

	base := rs[0]
	for _, c := range []struct {
		label string
		r     result
	}{{"改法A 预热池(5s)", rs[1]}, {"改法B 预扩5副本", rs[2]}, {"预扩9副本", rs[3]}} {
		cost := (c.r.replicaSec - base.replicaSec) / 3600 * 2 * 0.04 // 2 vCPU/副本、$0.04/vCPU·h
		fmt.Printf("%s：失败 %.0f→%.0f（-%d%%），SLO违约 %.1f%%→%.1f%%，容量成本 %+.4f 美元/15min\n",
			c.label, base.fail, c.r.fail,
			int((base.fail-c.r.fail)/base.fail*100),
			base.viol/base.served*100, c.r.viol/c.r.served*100, cost)
	}
}
