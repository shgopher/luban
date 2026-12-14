package main

import (
	"fmt"
	"math"
)

func main() {
	// 账 1：两个写入口都收到改价，最终值取决于谁后重放，不是两次写都保住。
	fmt.Println("[1] 写入口：A=99 B=88 同改一件商品；先A后B -> 88，先B后A -> 99（无约定就没有唯一答案）")

	// 账 2：本地写 2ms，最近副本 ACK 3ms，最慢副本 40ms。
	fmt.Println("[2] 返回点：异步 2ms；半同步 max(2,3)=3ms；全同步 max(2,3,40)=40ms")

	// 账 3：写入后 0–200ms 每 0.2ms 读一次，副本晚 120ms 才拿到。
	stale := 0
	for i := 0; i < 1000; i++ {
		if float64(i)*0.2 < 120 {
			stale++
		}
	}
	fmt.Printf("[3] 延迟窗口：%d/1000 次读到旧值 = %.1f%%（写后 0-200ms 均速读，副本晚 120ms）\n", stale, float64(stale)/10)

	// 账 4：1000 次探测抖动，按均值 50ms 的指数分布分位数生成。算例，不是线上实测。
	false100, false250 := 0, 0
	for i := 0; i < 1000; i++ {
		d := -50 * math.Log(1-(float64(i)+0.5)/1000)
		if d > 100 {
			false100++
		}
		if d > 250 {
			false250++
		}
	}
	fmt.Printf("[4] 切换误判：超时100ms %d/1000=%.1f%%；超时250ms %d/1000=%.1f%%\n", false100, float64(false100)/10, false250, float64(false250)/10)

	// 账 5：一条改 100 行的写，语句日志 60B，行日志 68B/行（字节口径沿用 18.3 的实测）。
	fmt.Printf("[5] 复制日志：100 行更新，语句 60B，行 %dB = %.0f 倍\n", 100*68, float64(100*68)/60)
}
