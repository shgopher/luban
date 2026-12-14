package main

import (
	"fmt"
	"time"
)

func main() {
	// 1. Go 的 time.Now() 同时存了墙钟读数和单调读数（打印里的 m=...）
	start := time.Now()
	fmt.Println("now:", start)
	fmt.Println("wall only:", start.Round(0)) // Round(0) 去掉单调读数，只剩墙钟
	time.Sleep(150 * time.Millisecond)
	fmt.Println("elapsed (monotonic):", time.Since(start))

	// 2. 过一次 JSON（等价落库 / 跨进程传输），单调读数就丢了
	raw, _ := start.MarshalJSON()
	var dbStart time.Time
	_ = dbStart.UnmarshalJSON(raw)
	end := time.Now()
	endRaw, _ := end.MarshalJSON()
	var dbEnd time.Time
	_ = dbEnd.UnmarshalJSON(endRaw)
	fmt.Println("after round-trip:", dbStart)
	fmt.Println("elapsed (wall only):", dbEnd.Sub(dbStart))

	// 3. 模拟一次校时回拨：把后一个真实采集到的墙钟值往前挪 2 秒
	stepped := dbEnd.Add(-2 * time.Second)
	fmt.Println("elapsed (simulated step-back):", stepped.Sub(dbStart))
}
