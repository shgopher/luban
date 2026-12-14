// 原理版：用纯 Go 把「误差 = 漂移 × 同步周期」和 TrueTime 的提交等待走一遍。
// 不连任何 NTP 服务，给定漂移率和同步周期，算出区间 [earliest, latest]，再演示提交要等多久。
package main

import (
	"fmt"
	"time"
)

// 晶振漂移：每走过 1 秒，时钟最多偏离真实时间 drift 秒。100ppm = 100×10^-6。
const drift = 100e-6

// epsilon 返回「距上次对时过了 period 秒后，时钟最多错多少秒」。
// 这就是不确定区间的一半宽度：真时间落在 [now-ε, now+ε] 里。
func epsilon(period time.Duration) time.Duration {
	return time.Duration(float64(period) * drift)
}

// interval 是一个 TrueTime 风格的时间区间：earliest <= 真实时间 <= latest。
type interval struct{ earliest, latest time.Time }

// now 用「墙上时间 ± ε」造出一个区间；生产版里 ε 由 chrony 的 root dispersion 给出。
func now(period time.Duration) interval {
	mid := time.Now()
	e := epsilon(period)
	return interval{earliest: mid.Add(-e), latest: mid.Add(e)}
}

// before 判断 a 是否一定早于 b：只有 a.latest < b.earliest 才敢下结论。
func before(a, b interval) bool { return a.latest.Before(b.earliest) }

func main() {
	fmt.Println("漂移 = 100ppm（每走 1 秒最多偏 0.0001 秒）")
	fmt.Println("同步周期 | 最大误差 ε | 提交等待 2ε")
	for _, p := range []time.Duration{8 * time.Second, 64 * time.Second, 300 * time.Second} {
		e := epsilon(p)
		fmt.Printf("%9v | %10v | %v\n", p, e, 2*e)
	}

	// 提交等待：事务取提交戳 s = tt.Now().latest，再等墙上时间越过 s+ε，
	// 也就是等到 tt.Now().earliest > s，前后共 2ε，之后所有新事务的戳都必然大于 s。
	p := 8 * time.Second
	e := epsilon(p)
	s := now(p).latest // 提交戳取“区间最晚端”
	target := s.Add(e) // 等到 earliest 越过 s，等价于墙上时间越过 s+ε
	begin := time.Now()
	time.Sleep(time.Until(target)) // 真实睡到 target
	elapsed := time.Since(begin)
	end := now(p)
	fmt.Printf("\n提交戳 s = start.latest；需等 2ε = %v，实际睡了 %v\n", 2*e, elapsed.Round(time.Microsecond))
	fmt.Printf("等待后 end.earliest(%v) >= s(%v) ? %v\n",
		end.earliest.Format("15:04:05.000000"), s.Format("15:04:05.000000"), !end.earliest.Before(s))
	fmt.Printf("第二个事务 Now().earliest 已越过 s → 它的时间戳必然大于本次提交戳\n")
	_ = before // 保留定序规则实现，生产版用得到
}
