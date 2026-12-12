// 正文摘录的最小版：只算三层管道的容量与 db 利用率。
package main

import "fmt"

type layer struct {
	name  string
	slots int     // 并发上限
	svc   float64 // 单请求耗时，秒
}

func (l layer) deliver() float64        { return float64(l.slots) / l.svc * 0.95 }
func (l layer) rho(qps float64) float64 { return qps * l.svc / float64(l.slots) }

func main() {
	gw := layer{"gateway", 64, 0.0002}
	db := layer{"db", 8, 0.005}
	for _, n := range []int{4, 8, 16, 32} {
		svc := layer{"service", n, 0.00258}
		tp := gw.deliver()
		if svc.deliver() < tp {
			tp = svc.deliver()
		}
		if db.deliver() < tp {
			tp = db.deliver()
		}
		fmt.Printf("service %2d：整体 %4.0f QPS，svc ρ=%4.1f%%，db ρ=%4.1f%%\n",
			n, tp, svc.rho(tp)*100, db.rho(tp)*100)
	}
	db16 := layer{"db", 16, 0.005}
	fmt.Printf("db 8→16 可交付：%.0f → %.0f QPS\n", db.deliver(), db16.deliver())
}
