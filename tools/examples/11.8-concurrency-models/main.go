// 11.8 原理版：四种单机并发模型的固定账本。
// 不联网、不取时钟、不用随机数；两端输出逐字一致。
package main

import "fmt"

// 模型参数取自生产版实测的数量级，取整后只用来看清乘法关系。
// 它们不是本机基准测试成绩，也不是稳态吞吐。
const (
	conns      = 10000 // 同时在线的连接数
	forkUS     = 800   // 起一个进程 ≈ 800 µs
	threadUS   = 40    // 起一个线程 ≈ 40 µs
	syscallUS  = 1     // 一次系统调用 ≈ 1 µs
	ppcSwitch  = 8     // 跨进程切换贵：页表要换
	tpcSwitch  = 2     // 同进程内线程切换：地址空间不变
	loopSwitch = 1     // 事件循环：一次循环只切一次
)

type model struct {
	name         string
	workers, fds int // 执行单元数、fd 总数
	start, calls int // 启动成本（µs）、系统调用次数
	switchCost   int // 一万次请求的切换总成本，µs
}

func main() {
	models := []model{
		{"PPC", conns, conns * 2, conns * forkUS, conns * 2, conns * ppcSwitch},
		{"TPC", conns, conns, conns * threadUS, conns * 2, conns * tpcSwitch},
		{"Reactor", 1, conns, 0, conns * 3, conns * loopSwitch / 10},
		{"Proactor", 1, conns, 0, conns * 2, conns * loopSwitch / 10},
	}
	fmt.Printf("conns=%d requests=%d\n", conns, conns)
	for _, m := range models {
		total := m.start + m.calls*syscallUS + m.switchCost
		fmt.Printf("%-9s workers=%5d fds=%5d start_us=%7d syscall_us=%5d switch_us=%5d total_s=%6.3f\n",
			m.name, m.workers, m.fds, m.start, m.calls, m.switchCost, float64(total)/1e6)
	}
}
