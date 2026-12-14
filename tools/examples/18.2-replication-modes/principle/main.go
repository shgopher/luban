// 18.2 原理版：同一笔写，三种返回点；以及“加副本”对尾延迟的相反作用。
// 全部延迟固定写死，不依赖网络，读者可以拿纸笔逐行核对。
package main

import "fmt"

func minOf(xs ...int) int {
	m := xs[0]
	for _, x := range xs {
		if x < m {
			m = x
		}
	}
	return m
}

func maxOf(xs ...int) int {
	m := xs[0]
	for _, x := range xs {
		if x > m {
			m = x
		}
	}
	return m
}

func main() {
	local := 2                 // 本地 fsync 完成时刻（ms）
	ack := []int{3, 5, 40}     // A/B/C 三个副本日志到达并写入的时刻（ms）
	have := func(at int) int {  // 主库宕机时，已有日志的副本数
		n := 0
		for _, t := range ack {
			if t <= at {
				n++
			}
		}
		return n
	}

	fmt.Println("=== 一次写入：返回时刻决定切换后这笔写还在不在 ===")
	fmt.Println("模式     返回时刻   已有日志的副本   这笔写能否被救回")
	for _, c := range []struct {
		name string
		at   int
	}{
		{"异步", local},
		{"半同步", maxOf(local, minOf(ack...))},
		{"全同步", maxOf(append([]int{local}, ack...)...)},
	} {
		rescue := "不能（没有副本拿到）"
		if have(c.at) > 0 {
			rescue = "能（若该副本一同宕机仍丢）"
		}
		if have(c.at) == len(ack) {
			rescue = "能（每个副本都有）"
		}
		fmt.Printf("%-6s %7dms %12d   %s\n", c.name, c.at, have(c.at), rescue)
	}

	base := []int{3, 5, 7, 11, 13} // 五个副本的正常延迟
	fmt.Println()
	fmt.Println("=== 第 10 次写：最慢那个副本抖动 +300ms ===")
	fmt.Println("副本数  全同步正常  全同步抖动  半同步正常  半同步抖动  异步")
	for _, n := range []int{1, 3, 5} {
		ds := append([]int{}, base[:n]...)
		jitter := append([]int{}, ds...)
		jitter[n-1] += 300
		fmt.Printf("%4d %10dms %10dms %10dms %10dms %7dms\n",
			n, maxOf(ds...), maxOf(jitter...), minOf(ds...), minOf(jitter...), local)
	}
}
