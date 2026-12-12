package main

import "fmt"

// 一条提交的时间线：t 是本机毫秒，eps 是 TrueTime 的不确定半径。
// 三种方案都给这一条提交定序，只是把代价放在不同地方。

type commit struct {
	name string
	ts   int // 写进事务的时间戳
	wait int // 提交前额外等待的毫秒数
	hops int // 取时间戳的网络往返次数
	redo int // 因不确定冲突而重启的次数
}

func trueTime(t, eps int) commit {
	_, latest := t-eps, t+eps // TT.now() 返回区间，不是一个点
	return commit{"TrueTime", latest, latest - t, 0, 0} // 等到 latest 过去
}

func tso(t, rtt, last int) commit {
	ts := t + rtt
	if ts <= last {
		ts = last + 1 // PD 保证单调递增
	}
	return commit{"TSO", ts, 0, 1, 0}
}

func hlc(t, lastPhysical, lastLogical int) (commit, int, int) {
	physical, logical := t, 0
	if t == lastPhysical {
		logical = lastLogical + 1
	} else if t < lastPhysical {
		physical, logical = lastPhysical, lastLogical+1 // 本地钟落后就借对端的
	}
	ts := physical*1000 + logical
	if t == lastPhysical && lastLogical >= 3 {
		return commit{"HLC", ts, 0, 0, 1}, physical, logical // 不确定 → 重启
	}
	return commit{"HLC", ts, 0, 0, 0}, physical, logical
}

func main() {
	const t, eps, rtt = 10, 7, 2
	a := trueTime(t, eps)
	b := tso(t, rtt, 11)
	c, p, l := hlc(t, 10, 3)
	fmt.Printf("输入：本机时间 t=%dms，ε=%dms，取 TSO 往返=%dms，上一次 HLC=(%d,%d)\n", t, eps, rtt, 10, 3)
	fmt.Printf("%-10s %-12s %-10s %-10s %s\n", "方案", "时间戳", "额外等待", "网络往返", "结果")
	for _, x := range []commit{a, b, c} {
		result := "直接提交"
		if x.redo > 0 {
			result = "不确定 → 重启事务后提交"
		}
		fmt.Printf("%-10s %-12d %-10d %-10d %s\n", x.name, x.ts, x.wait, x.hops, result)
	}
	fmt.Printf("手算：TrueTime 区间=[%d,%d]，选上界 %d，再等 %dms；TSO %d+%d=%d；HLC=(%d,%d)→%d\n",
		t-eps, t+eps, a.ts, a.wait, t, rtt, b.ts, p, l, c.ts)
}
