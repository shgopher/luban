// 32.1 原理版：只用 Go 标准库，演示「写侧扫事件日志」与「读侧查投影」的差别，
// 以及投影落后时的「读己之写」问题。输入是 6 条订单事件，数字手算见正文。
package main

import (
	"fmt"
	"time"
)

type event struct {
	seq    int
	id     string
	status string
	amount int
}

func main() {
	log := []event{
		{1, "o1", "placed", 100}, {2, "o2", "placed", 200},
		{3, "o1", "paid", 100}, {4, "o3", "placed", 300},
		{5, "o2", "paid", 200}, {6, "o3", "paid", 300},
	}

	// 写侧没有读模型时，要问 o3 的状态只能从头折叠事件日志。
	scanned, writeStatus := 0, ""
	for _, e := range log {
		scanned++
		if e.id == "o3" {
			writeStatus = e.status
		}
	}
	fmt.Printf("写侧扫日志：id=o3 status=%s 扫描事件=%d\n", writeStatus, scanned)

	// 读侧投影只消费到 seq=4，seq=5/6 还没到，查 map 一次拿到旧值。
	view := map[string]string{}
	for _, e := range log {
		if e.seq > 4 {
			break
		}
		view[e.id] = e.status
	}
	fmt.Printf("读侧落后2条：id=o3 status=%s 查map次数=1\n", view["o3"])

	// 追平后再查，同一个查询得到与写侧一致的值。
	for _, e := range log[4:] {
		view[e.id] = e.status
	}
	fmt.Printf("读侧追平：id=o3 status=%s\n", view["o3"])

	// 查询形状的价值：20 万事件里数「已支付多少单」。
	// 写侧扫全表；读侧在建投影时顺手维护计数，查询只读一个整数。
	const n = 200_000
	big := make([]event, 0, n)
	statusCount := map[string]int{"placed": 0, "paid": 0}
	paid := 0
	buildStart := time.Now()
	for i := 1; i <= n; i++ {
		st := "placed"
		if i%2 == 0 {
			st = "paid"
			paid++
		}
		statusCount[st]++
		big = append(big, event{i, fmt.Sprintf("o%d", i), st, i})
	}
	build := time.Since(buildStart)

	scanStart := time.Now()
	scanPaid := 0
	for _, e := range big {
		if e.status == "paid" {
			scanPaid++
		}
	}
	scanDur := time.Since(scanStart)

	// 单次查一个整数太短，测 1 万次再算单次，避免计时器分辨率把结果变成 0。
	const rounds = 10_000
	viewStart := time.Now()
	for i := 0; i < rounds; i++ {
		sink += statusCount["paid"] // 投影在写入时就维护好的计数
	}
	viewDur := time.Since(viewStart)
	perQuery := viewDur / rounds

	fmt.Printf("20万事件：扫日志数paid=%d 耗时=%v（建日志 %v）\n", scanPaid, scanDur, build)
	fmt.Printf("20万事件：查预聚合计数=%d 1万次耗时=%v 单次约=%v 约快 %.0f 倍\n", paid, viewDur, perQuery, float64(scanDur)/float64(perQuery))
}

var sink int
