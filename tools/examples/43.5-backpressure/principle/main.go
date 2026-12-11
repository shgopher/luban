// 43.5 积压与背压：原理版。不装任何组件，只用整数算术。
//
// 三件事：
//  1. 三个数（L / P / C）决定积压能不能排空，排空要多久；
//  2. 分区倾斜下，“总 lag”和“最大分区 lag”算出来差几倍；
//  3. 同样的进出流量，三种缓冲策略（无界 / 有界丢弃 / 有界暂停生产）
//     分别把压力留在哪：内存、垃圾桶，还是生产端。
package main

import (
	"fmt"
	"strings"
	"unicode"
)

// pad 按“显示宽度”补齐空格：汉字占两格，ASCII 占一格。
// 中英混排时 %-10s 会对不齐，输出要贴进书里，所以自己算宽度。
func pad(s string, w int) string {
	width := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || r == '（' || r == '）' || r == '，' || r == '：' {
			width += 2
		} else {
			width++
		}
	}
	if width >= w {
		return s
	}
	return s + strings.Repeat(" ", w-width)
}

func main() {
	partOne()
	partTwo()
	partThree()
}

// ---------- 一、三个数 ----------

func partOne() {
	const (
		lag     = 1_000_000.0 // L：当前积压条数
		produce = 10_000.0    // P：生产速率，条/秒
	)
	fmt.Printf("== 1. 三个数：L=%.0f 条，P=%.0f 条/秒 ==\n\n", lag, produce)
	fmt.Printf("%s%s%s%s\n", pad("消费C", 10), pad("净消化", 10), pad("排空时间", 24), "判定")
	for _, c := range []float64{8000, 9500, 10000, 11000, 12000, 15000, 20000} {
		net := c - produce
		if net <= 0 {
			fmt.Printf("%s%s%s%s\n", pad(fmt.Sprintf("%.0f", c), 10), pad(fmt.Sprintf("%.0f", net), 10),
				pad("排不空", 24), "C<=P：lag 只涨不降，必须扩容或降生产")
			continue
		}
		sec := lag / net
		fmt.Printf("%s%s%s%s\n", pad(fmt.Sprintf("%.0f", c), 10), pad(fmt.Sprintf("%.0f", net), 10),
			pad(fmt.Sprintf("%.0fs（%.1f 分钟）", sec, sec/60), 24), "能排空")
	}
	fmt.Println("\n读数：净消化 1000 条/秒时，100 万条要 1000 秒；净消化 10000 条/秒时，只要 100 秒。")
	fmt.Println("排空时间对‘净消化’是反比，对‘余量百分比’却极其敏感：")
	fmt.Println("余量只剩 10%（C=11000）时，一次 10% 的流量高峰就把净消化吃回 0，lag 立刻掉头向上。")
}

// ---------- 二、分区倾斜 ----------

func partTwo() {
	fmt.Println("\n== 2. 分区倾斜：总 lag 和最大分区 lag 不是一回事 ==")
	parts := []float64{400_000, 200_000, 150_000, 100_000, 60_000, 40_000,
		20_000, 15_000, 8_000, 4_000, 2_000, 1_000}
	total, maxLag := 0.0, 0.0
	for _, l := range parts {
		total += l
		if l > maxLag {
			maxLag = l
		}
	}
	avg := total / float64(len(parts))
	// 12 个分区、12 个消费者，一人一个分区；总消费能力 12000 条/秒，总生产 10000 条/秒
	perPartC := 12_000.0 / float64(len(parts))
	perPartP := 10_000.0 / float64(len(parts))
	fmt.Printf("12 个分区，总 lag %.0f 条，单分区最大 %.0f 条（是均值的 %.1f 倍）\n", total, maxLag, maxLag/avg)
	fmt.Printf("一人一个分区：单分区消费 %.0f 条/秒、生产 %.1f 条/秒，净消化只剩 %.1f 条/秒\n",
		perPartC, perPartP, perPartC-perPartP)
	fmt.Printf("按总 lag 算：%.0f 秒排空\n", total/(12_000.0-10_000.0))
	fmt.Printf("按最大分区算：%.0f 秒排空——其它 11 个分区早排空了，它还在追\n",
		maxLag/(perPartC-perPartP))
	fmt.Println("结论：报 lag 要报最大分区，不是总和；扩容前先看是不是只有那一个分区在积压。")
}

// ---------- 三、三种控制策略 ----------

// simulate 以 1 毫秒为步长推进，全程确定性，输出和手算一致。
// 生产：每毫秒 pPerMs 条；消费：每 consumeEvery 毫秒处理 1 条（即 1000/consumeEvery 条/秒）。
func simulate(mode string, pPerMs, durMs, capacity, consumeEvery int) (peak, dropped, blocked, processed, maxWait int) {
	buf := make([]int, 0, 4096) // 缓冲里存每条消息的入队时刻
	for t := 0; t < durMs; t++ {
		for i := 0; i < pPerMs; i++ {
			switch mode {
			case "unbounded":
				buf = append(buf, t)
			default: // drop / pause 都受 capacity 限制
				if len(buf) < capacity {
					buf = append(buf, t)
				} else if mode == "drop" {
					dropped++
				} else {
					blocked++ // pause：生产端被卡住，消息根本没进来
				}
			}
			if len(buf) > peak {
				peak = len(buf)
			}
		}
		if t%consumeEvery == 0 && len(buf) > 0 {
			if w := t - buf[0]; w > maxWait {
				maxWait = w
			}
			buf = buf[1:]
			processed++
		}
	}
	// 结束时缓冲里最老一条已经等了多久
	if len(buf) > 0 {
		if w := durMs - buf[0]; w > maxWait {
			maxWait = w
		}
	}
	return peak, dropped, blocked, processed, maxWait
}

func partThree() {
	fmt.Println("\n== 3. 同样的进出流量，三种缓冲策略把压力留在哪 ==")
	const (
		pPerMs       = 2 // 生产 2000 条/秒
		durMs        = 10_000
		capacity     = 300 // 有界缓冲 300 条
		consumeEvery = 5   // 消费 200 条/秒（每条 5 毫秒）
	)
	fmt.Printf("输入：生产 %d 条/秒，消费 %d 条/秒，跑 %d 秒，有界缓冲容量 %d 条\n\n",
		pPerMs*1000, 1000/consumeEvery, durMs/1000, capacity)
	fmt.Printf("%s%s%s%s%s%s\n", pad("策略", 16), pad("缓冲峰值", 12), pad("丢弃", 10),
		pad("卡在生产端", 14), pad("处理完", 10), "结束时队首已等")

	got := map[string][2]int{}
	for _, mode := range []string{"unbounded", "drop", "pause"} {
		peak, dropped, blocked, processed, wait := simulate(mode, pPerMs, durMs, capacity, consumeEvery)
		name := map[string]string{"unbounded": "无界缓冲", "drop": "有界+丢弃", "pause": "有界+暂停生产"}[mode]
		fmt.Printf("%s%s%s%s%s%d ms\n", pad(name, 16), pad(fmt.Sprintf("%d", peak), 12),
			pad(fmt.Sprintf("%d", dropped), 10), pad(fmt.Sprintf("%d", blocked), 14),
			pad(fmt.Sprintf("%d", processed), 10), wait)
		got[mode] = [2]int{peak, wait}
	}

	fmt.Println("\n手算对账：")
	fmt.Println("  无界：10 秒生产 20000 条、消费 2000 条，缓冲峰值 20000-2000 = 18000 条；")
	fmt.Println("        队首那条从队列开始堆起就一直排着，到结束时已等 9000ms；剩下 18000 条按 200 条/秒排完还要 90 秒。")
	fmt.Println("  丢弃：缓冲被 300 条卡住，丢弃 20000-2000-300 = 17700 条；")
	fmt.Println("  暂停：生产端一共只放进来 2000+300 = 2300 条，剩下 17700 条卡在生产者手里。")
	fmt.Println("        有界时队首最多等 300/200 = 1.5 秒——仿真量到 1499~1500ms，差的 1 毫秒是步长带来的采样误差。")
	if got["unbounded"][0] != 18000 || got["unbounded"][1] != 9000 {
		panic("无界缓冲的手算和仿真对不上")
	}
	fmt.Println("\n结论：三种策略的处理速度一样（都是 200 条/秒），差别只在多出来的 18000 条去哪——")
	fmt.Println("内存、垃圾桶，还是生产端。背压就是选第三个：让生产者慢下来，而不是把货囤在中间。")
}
