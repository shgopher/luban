// 原理版：一条数据链路上，每一层“最坏能旧多久”和“重建要多久”。
//
// 两个模型错误都在这几行里：
//  1. 把并行分支的延迟加起来 → 数字虚高（缓存和数仓是两条路，不是前后脚）
//  2. 把“能重建”当成“随时能重建” → 重建要按数据量除以回放吞吐算时间
package main

import (
	"fmt"
	"strings"
)

type layer struct {
	name      string
	role      string  // 主数据 / 副本 / 派生 / 缓存
	up        int     // 上游下标，-1 表示它就是源头
	lagSec    float64 // 本跳相对上游的延迟
	rebuildGB float64 // 全量重建要处理的数据量（GB）
}

// 一条链路：每一层的“上游”只有一个。缓存挂在主库上，数仓挂在 DWD 上，
// 它们互为旁路，不是前后关系——这正是不能把各层延迟简单相加的原因。
var layers = []layer{
	{"订单主库（MySQL）", "主数据", -1, 0, 0},
	{"同城只读副本", "副本", 0, 0.5, 800},
	{"跨地域副本", "副本", 0, 2.0, 800},
	{"数仓明细层（DWD）", "派生", 0, 60, 1200},
	{"数仓汇总层（DWS）", "派生", 3, 300, 200},
	{"搜索索引", "派生", 3, 5, 150},
	{"Redis 缓存", "缓存", 0, 600, 20},
}

// 重算/回放吞吐：0.5 GB/s 是本节的设计假设（一台机器、单线程回放），不是基准测试结果
const replayGBPerSec = 0.5

// 沿“上游链”累加：一层的陈旧 = 自己这一跳 + 上游的陈旧。
// 只能在一条路径上累加，不能把兄弟节点加起来。
func staleAt(i int) float64 {
	if layers[i].up < 0 {
		return layers[i].lagSec
	}
	return layers[i].lagSec + staleAt(layers[i].up)
}

func pathOf(i int) string {
	if layers[i].up < 0 {
		return layers[i].name
	}
	return pathOf(layers[i].up) + " → " + layers[i].name
}

// pad 按显示宽度补空格：中文占两格，用 %-20s 会把表格排歪
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if r > 0x1100 {
			n += 2
		} else {
			n++
		}
	}
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func main() {
	fmt.Printf("%s %s %8s %9s  %s\n", pad("层", 22), pad("角色", 8), "本跳延迟", "路径陈旧", "全量重建")
	worst, worstIdx, sumAll := 0.0, 0, 0.0
	for i, l := range layers {
		s := staleAt(i)
		rebuild := "—(源头，只能靠备份)"
		if l.role != "主数据" {
			rebuild = fmt.Sprintf("%.0f 分钟", l.rebuildGB/replayGBPerSec/60)
		}
		fmt.Printf("%s %s %7.1fs %8.1fs  %s\n", pad(l.name, 22), pad(l.role, 8), l.lagSec, s, rebuild)
		sumAll += l.lagSec
		if s > worst {
			worst, worstIdx = s, i
		}
	}

	fmt.Printf("\n最坏能旧多久：%.1f 秒\n路径：%s\n", worst, pathOf(worstIdx))
	fmt.Printf("如果把所有层的延迟直接相加，会得到 %.1f 秒——那是错的：兄弟分支是并行的，不是串行的。\n", sumAll)
	fmt.Println("\n主数据没有重建路径：它自己就是源头，只能靠备份 + binlog 回放，所以备份必须单独演练。")
}
