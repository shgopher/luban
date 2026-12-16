package main

import "fmt"

// 这份程序只算四笔账，输入全部写死，换机器跑数字不变。
// 账 1：光纤单向约 5μs/km，往返就是 10μs/km；1ms = 1000μs。
// 账 2：两个 AZ 独立故障时，整体不可用 = 各自不可用相乘。
// 账 3：挂掉一个 AZ 后，剩下的副本够不够多数派（N/2 + 1）。
// 账 4：一次业务请求跨 AZ 的次数 × 单次跨 AZ RTT。

type layout struct {
	name   string
	n      int // 总副本数
	lost   int // 一个 AZ 挂掉带走的副本数
	quorum int // 写入需要的最少存活副本
}

func main() {
	for _, km := range []float64{50, 1000, 10000} {
		fmt.Printf("distance_km=%.0f rtt_floor_ms=%.2f\n", km, km*0.01)
	}

	const az = 0.999
	independent := 1 - (1-az)*(1-az)
	withSharedDB := independent * az
	fmt.Printf("independent_2az=%.6f%% shared_db_2az=%.4f%%\n", independent*100, withSharedDB*100)

	cases := []layout{
		{"3_in_1_az", 3, 3, 2},
		{"3_across_3_az", 3, 1, 2},
		{"2_across_2_az", 2, 1, 2},
	}
	for _, c := range cases {
		alive := c.n - c.lost
		writable := "no"
		if alive >= c.quorum {
			writable = "yes"
		}
		fmt.Printf("layout=%s alive=%d quorum=%d writable=%s\n", c.name, alive, c.quorum, writable)
	}

	const crossAZMs = 1.5
	fmt.Printf("chain4_cross_az_ms=%.1f chatty20_cross_az_ms=%.1f\n", 4*crossAZMs, 20*crossAZMs)
}
