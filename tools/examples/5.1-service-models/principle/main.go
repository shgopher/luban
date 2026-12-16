// 5.1 原理版：三刀责任边界里的「账」——固定参数、无网络、无云账号。
// 单价为比较用的设定值，不是云厂商报价；改参数即可复算。
package main

import (
	"fmt"
	"math"
)

const (
	secMo  = 730 * 3600.0 // 一个月的秒数
	gbSec  = 0.0000166667 // $/GB-秒
	perReq = 0.20 / 1e6   // $/次
	instMo = 31.0         // $/月，1 vCPU / 2 GiB
	durSec = 0.2          // 单次执行 200ms
)

// faasCost：只为实际忙碌的并发秒付费（均值付费）
func faasCost(avgC, memGB float64) float64 {
	busy := avgC * secMo
	return busy*memGB*gbSec + busy/durSec*perReq
}

// iaasCost：按峰值并发折算整机实例数（峰值付费）
func iaasCost(avgC, cpuPerRun, memGB, duty float64) float64 {
	peak := avgC / duty
	inst := math.Max(peak*cpuPerRun, peak*memGB/2)
	return math.Max(1, math.Ceil(inst)) * instMo
}

func main() {
	fmt.Println("平均并发 峰均比 IO_FaaS IO_IaaS CPU_FaaS CPU_IaaS")
	for _, duty := range []float64{0.1, 0.5, 0.9} {
		for _, c := range []float64{10, 100, 1000} {
			fmt.Printf("%.0f %.1f %.0f %.0f %.0f %.0f\n", c, 1/duty,
				faasCost(c, 0.25), iaasCost(c, 0.05, 0.25, duty),
				faasCost(c, 1.7), iaasCost(c, 1.0, 1.7, duty))
		}
	}
	fmt.Printf("打包 256MiB函数/2GiB实例=%d 1vCPU函数/1vCPU实例=%d\n",
		int(2/0.25), int(1/1.0))
	fmt.Printf("闲时账 100并发每天2小时 FaaS=%.2f IaaS峰值=%.0f\n",
		faasCost(100.0*2.0/24.0, 0.25), iaasCost(100, 0.05, 0.25, 2.0/24.0))
}
