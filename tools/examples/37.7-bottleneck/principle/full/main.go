// 37.7 原理版完整实现：在最小版基础上加入 Erlang-C 的 P99 估算。
// 正文只摘录最小版；这里保留排队视角的完整算术，便于复核 100→63ms 那一行。
package main

import (
	"fmt"
	"math"
)

func erlangC(c int, a float64) float64 {
	term, sum := 1.0, 1.0
	for k := 1; k < c; k++ {
		term *= a / float64(k)
		sum += term
	}
	term *= a / float64(c)
	rho := a / float64(c)
	if rho >= 1 {
		return 1
	}
	head := term * float64(c) / (float64(c) - a)
	return head / (sum + head)
}

type layer struct {
	name    string
	servers int
	svc     float64
}

func (l layer) capacity() float64  { return float64(l.servers) / l.svc }
func (l layer) sustained() float64 { return l.capacity() * 0.95 }

func (l layer) stats(lam float64) (rho, mean, p99 float64) {
	a := lam * l.svc
	rho = a / float64(l.servers)
	if rho >= 1 {
		return rho, math.Inf(1), math.Inf(1)
	}
	c := erlangC(l.servers, a)
	slack := float64(l.servers)/l.svc - lam
	mean = c/slack + l.svc
	p99 = l.svc
	if c > 0.01 {
		if v := l.svc + math.Log(c/0.01)/slack; v > p99 {
			p99 = v
		}
	}
	return rho, mean, p99
}

func describe(ls []layer) (tp float64, bottleneck string) {
	tp = math.Inf(1)
	for _, l := range ls {
		if s := l.sustained(); s < tp {
			tp, bottleneck = s, l.name
		}
	}
	return tp, bottleneck
}

func main() {
	gateway := layer{"gateway", 64, 0.0002}
	db := layer{"db", 8, 0.005}
	fmt.Println("三层管道：gateway(64×0.2ms) → service(可扩×2.58ms) → db(8×5ms)")
	fmt.Printf("%-8s %9s %8s %10s %8s %10s %8s %10s\n",
		"service", "整体QPS", "svc ρ", "svc P99", "db ρ", "db P99", "整体均延", "瓶颈层")
	var first, last, p99First, p99Last float64
	for i, n := range []int{4, 8, 16, 32} {
		svc := layer{"service", n, 0.00258}
		tp, bn := describe([]layer{gateway, svc, db})
		_, mg, pg := gateway.stats(tp)
		rs, ms, ps := svc.stats(tp)
		rd, md, pd := db.stats(tp)
		fmt.Printf("%-8d %9.0f %7.1f%% %9.1fms %7.1f%% %9.1fms %9.1fms %10s\n",
			n, tp, rs*100, ps*1000, rd*100, pd*1000, (mg+ms+md)*1000, bn)
		if i == 0 {
			first, p99First = tp, pg+ps+pd
		}
		last, p99Last = tp, pg+ps+pd
	}
	fmt.Printf("service 4→32：整体吞吐 %.0f → %.0f QPS（%+.1f%%），端到端 P99 %.0f → %.0f ms\n",
		first, last, (last-first)/first*100, p99First*1000, p99Last*1000)

	db2 := layer{"db", 16, 0.005}
	svc2 := layer{"service", 16, 0.00258}
	tp2, bn2 := describe([]layer{gateway, svc2, db2})
	_, _, pg2 := gateway.stats(tp2)
	rs2, _, ps2 := svc2.stats(tp2)
	rd2, _, pd2 := db2.stats(tp2)
	fmt.Printf("扩对那层：%.0f QPS（瓶颈 %s），svc ρ=%.1f%%，db ρ=%.1f%%，端到端 P99 %.0f ms，%+.0f%%\n",
		tp2, bn2, rs2*100, rd2*100, (pg2+ps2+pd2)*1000, (tp2-last)/last*100)
}
