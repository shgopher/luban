// 41.12 原理版：ziplist 与 listpack 的字节账，以及「前一项长度」为什么会连锁。
//
// 这个程序不连 Redis。它按 ziplist.c / listpack.c 的编码规则自己算字节：
//   ziplist  entry = prevlen（1 或 5 字节）+ encoding + data
//   listpack entry = encoding + data + 自身长度（backlen，1~5 字节）
// 算出来的每项字节数可以拿 Redis 的 MEMORY USAGE 对拍（见 prod/）。
//
// 跑法：go run .
package main

import "fmt"

// prevlenSize：记「前一项总长」用几个字节。ziplist 的规则。
// 前一项 ≤ 253 字节 → 1 字节；否则 → 5 字节（1 字节 0xFE 标记 + 4 字节长度）。
func prevlenSize(prevTotal int) int {
	if prevTotal <= 253 {
		return 1
	}
	return 5
}

// dataHeaderSize：字符串内容前面那几个字节（长度 + 编码方式）。
// ziplist：<64 用 1 字节，<16384 用 2 字节，再大用 5 字节。
// listpack：<64 用 1 字节，<4096 用 2 字节，再大用 5 字节 —— 第二档上限不同，别混用。
func ziplistHeader(n int) int {
	switch {
	case n < 64:
		return 1
	case n < 16384:
		return 2
	default:
		return 5
	}
}

func listpackHeader(n int) int {
	switch {
	case n < 64:
		return 1
	case n < 4096:
		return 2
	default:
		return 5
	}
}

// backlenSize：listpack 把「这一项自己多长」写在项尾，供反向遍历。
// 长度 1..127 → 1 字节，之后每 7 位加 1 字节。
func backlenSize(body int) int {
	switch {
	case body <= 127:
		return 1
	case body <= 16383:
		return 2
	case body <= 2097151:
		return 3
	default:
		return 5
	}
}

// ziplistLen / listpackLen：整块的字节数。ziplist 头 11 字节 + 末尾 1 字节；
// listpack 头 6 字节 + 末尾 1 字节。
func ziplistLen(dataLens []int) int {
	total := 12
	prev := 0
	for _, n := range dataLens {
		e := prevlenSize(prev) + ziplistHeader(n) + n
		total += e
		prev = e
	}
	return total
}

func listpackLen(dataLens []int) int {
	total := 7
	for _, n := range dataLens {
		body := listpackHeader(n) + n
		total += body + backlenSize(body)
	}
	return total
}

// cascade：在表头插入一个 big 字节的元素，数后面有多少项被迫改写自己的长度字段。
// dataLen 是原有每一项的内容长度，n 是项数。返回 (被改写的项数, 多出的字节)。
// 每一步只做一件事：看这一项记的「前一项长度」要不要从 1 字节换成 5 字节。
func cascade(dataLen, n, big int) (affected, extra int) {
	prev := big                 // 新插入的元素成了第一项的「前一项」
	origPrev := 1               // 原来每一项的前一项都 ≤253，占 1 字节
	for i := 0; i < n; i++ {
		self := prevlenSize(prev) + ziplistHeader(dataLen) + dataLen
		if need := prevlenSize(prev); need > origPrev {
			affected++
			extra += need - origPrev
		}
		prev = self // 下一项看到的「前一项长度」= 这一项现在的总长
	}
	return
}

func main() {
	fmt.Println("== 每项内容多大时，两种布局各占多少字节 ==")
	fmt.Printf("  %-10s %-12s %-12s %s\n", "内容长度", "ziplist 项", "listpack 项", "差")
	for _, n := range []int{5, 20, 60, 100, 240, 5000} {
		z := 1 + ziplistHeader(n) + n            // prevlen 1 字节 + 编码头 + 内容
		body := listpackHeader(n) + n
		l := body + backlenSize(body)            // 编码头 + 内容 + 自身长度
		fmt.Printf("  %-12d %-14d %-14d %+d\n", n, z, l, l-z)
	}

	fmt.Println("\n== 5000 项、每项内容 240 字节：两块各占多少 ==")
	data := make([]int, 5000)
	for i := range data {
		data[i] = 240
	}
	zl, lp := ziplistLen(data), listpackLen(data)
	fmt.Printf("  ziplist  %8d 字节\n", zl)
	fmt.Printf("  listpack %8d 字节（差 %+d，%.1f%%）\n", lp, lp-zl, 100*float64(lp-zl)/float64(zl))

	fmt.Println("\n== 往表头插入一个 300 字节元素：后面有多少项被迫改写 ==")
	fmt.Printf("  %-14s %-12s %-12s %s\n", "原有项总长", "改写项数", "额外字节", "连锁是否传下去")
	for _, total := range []int{240, 247, 250, 253} {
		dataLen := total - 1 - ziplistHeader(total) // 反推内容长度
		a, e := cascade(dataLen, 5000, 300)
		stop := "第一项就停"
		if a > 1 {
			stop = "一路传到最后"
		}
		fmt.Printf("  %-16d %-14d %-14d %s\n", total, a, e, stop)
	}

	fmt.Println("\n读法：247 与 250 只差 3 个字节，改写项数从 1 跳到 5000。")
	fmt.Println("灾难不看元素多大，看它离 253 这条编码边界有多近。")
}
