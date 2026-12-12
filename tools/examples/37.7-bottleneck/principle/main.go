// 37.7 原理版：所有数字都由输入算出来，不查表、不猜。
package main

import "fmt"

type layer struct {
	name  string
	slots int     // 并发上限：协程池大小 / DB 连接数 / 工作线程
	svc   float64 // 单请求服务时间，秒
}

func (l layer) capacity() float64       { return float64(l.slots) / l.svc }
func (l layer) deliver() float64        { return l.capacity() * 0.95 } // 留 5% 给超时与重试
func (l layer) rho(qps float64) float64 { return qps * l.svc / float64(l.slots) }

func bottleneck(ls ...layer) (float64, string) {
	tp, name := 1e18, ""
	for _, l := range ls {
		if l.deliver() < tp {
			tp, name = l.deliver(), l.name
		}
	}
	return tp, name
}

func main() {
	fmt.Println("一、阿姆达尔：串行比例 s=0.05，可并行部分再大也封顶")
	for _, n := range []int{1, 4, 8, 32} {
		fmt.Printf("  N=%-3d 加速比 %.2f\n", n, 1.0/(0.05+0.95/float64(n)))
	}
	fmt.Printf("  N→∞ 加速比 %.0f\n\n", 1.0/0.05)

	gw := layer{"gateway", 64, 0.0002}
	svc4 := layer{"service", 4, 0.00258}
	svc16 := layer{"service", 16, 0.00258}
	svc32 := layer{"service", 32, 0.00258}
	db8 := layer{"db", 8, 0.005}
	db16 := layer{"db", 16, 0.005}

	fmt.Println("二、三层管道：gateway(64×0.2ms) → service(可扩×2.58ms) → db(8×5ms)")
	for _, l := range []layer{gw, svc4, db8} {
		fmt.Printf("  %-8s 并发 %-3d 服务时间 %5.2fms 容量 %8.0f 可交付 %8.0f\n",
			l.name, l.slots, l.svc*1000, l.capacity(), l.deliver())
	}
	tp4, bn4 := bottleneck(gw, svc4, db8)
	tp32, bn32 := bottleneck(gw, svc32, db8)
	tpFix, bnFix := bottleneck(gw, svc16, db16)
	fmt.Printf("  只扩 service 4→32：%.0f → %.0f QPS（%+.1f%%），瓶颈 %s → %s\n",
		tp4, tp32, (tp32-tp4)/tp4*100, bn4, bn32)
	fmt.Printf("  db ρ：%.1f%% → %.1f%%（扩别的层，它一直贴着上限）\n",
		db8.rho(tp4)*100, db8.rho(tp32)*100)
	fmt.Printf("  扩对层 db 8→16、service 4→16：%.0f → %.0f QPS（%+.0f%%），瓶颈仍是 %s\n\n",
		tp32, tpFix, (tpFix-tp32)/tp32*100, bnFix)

	fmt.Println("三、几个具体上限（MB 按 10^6 字节）")
	ports := 60999 - 32768 + 1
	fmt.Printf("  本地端口 %d 个，TIME_WAIT 60s → %.0f 连接/秒\n", ports, float64(ports)/60)
	fmt.Printf("  64KB/40ms = %.1f MB/s（%.1f Mbps）；1MB/40ms = %.0f MB/s\n",
		0.064/0.04, 0.064/0.04*8, 1.0/0.04)
	fmt.Printf("  10GbE 84 字节小包 = %.2f Mpps（先撞 PPS 再撞带宽）\n", 10e9/(84*8)/1e6)
	fmt.Printf("  连接池 20 / RT 50ms = %.0f QPS；32 实例×池 20 = %d > MySQL 默认 151\n\n",
		20/0.05, 32*20)

	fmt.Println("四、交叉验证与水位")
	fmt.Printf("  1000 QPS×50ms = %.0f 并发；1000 QPS×200ms = %.0f 并发\n", 1000*0.05, 1000*0.2)
	for _, rho := range []float64{0.5, 0.8, 0.9, 0.95} {
		fmt.Printf("  ρ=%.2f：排队 Wq/S=%.0f，总响应 R/S=%.0f\n", rho, rho/(1-rho), 1/(1-rho))
	}

	u, wait, errs := 0.20, 120, 3
	verdict := "利用率高"
	switch {
	case errs > 0:
		verdict = "有错误：已经打满"
	case wait > 0:
		verdict = "有排队：已过拐点"
	case u > 0.8:
		verdict = "快满了"
	}
	fmt.Printf("\n五、USE 三问：U=%.0f%%，S=%d，E=%d → %s\n", u*100, wait, errs, verdict)
}
