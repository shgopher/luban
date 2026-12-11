package main

// 43.6 原理版：一个进程内的"最小 broker + 消费循环"。
//
// 只回答一个问题：位点提交的时机、和去重表的存在与否，
// 在"崩溃 + 重启"这一刻会分别留下几条重复、几条丢失。
//
// 全部在内存里，没有 broker、没有网络、没有 sleep，
// 所以每一行数字都能拿纸笔核出来——这正是它和生产版的分工：
// 这里证明"机制必然如此"，生产版证明"真实客户端确实这样"。

import (
	"fmt"
	"strings"
	"unicode"
)

// pad 按"显示宽度"补空格：一个汉字占两格，用 %-10s 会错位。
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || r == '（' || r == '）' {
			n += 2
		} else {
			n++
		}
	}
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

const (
	nMsgs       = 20 // 消息条数
	commitEvery = 5  // 每处理 5 条提交一次位点
	crashAt     = 12 // 处理到第 12 条时进程被 kill -9
)

type policy struct {
	name        string
	commitFirst bool   // true：先把位点推到本批末尾，再处理（at-most-once）
	dedupe      string // ""：没有去重表；"atomic"：SETNX/唯一键；"check-set"：先查再插
}

type result struct {
	attempts  int // 处理函数被调用的次数（含重复投递带来的重放）
	effects   int // 业务表真正写进去的行数
	dups      int // 同一条消息被重复执行的次数（没有去重表时）
	hits      int // 去重命中、直接跳过的次数
	lost      int // 提交了但没处理的条数
	committed int // 崩溃那一刻 broker 上的位点
	applied   int // 崩溃前真正处理完的条数
}

// apply 执行一条消息。dedupe 为空时每次都会写业务表；
// 否则先尝试"原子占位"，占不到就跳过。
func apply(i int, p policy, seen map[int]bool, r *result) {
	r.attempts++
	switch p.dedupe {
	case "atomic":
		if seen[i] {
			r.hits++
			return
		}
		seen[i] = true
		r.effects++
	case "check-set":
		// 先查再插：单线程下看起来也对，问题只在并发时才暴露（见第三节）
		if seen[i] {
			r.hits++
			return
		}
		seen[i] = true
		r.effects++
	default:
		if seen[i] {
			r.dups++
		}
		seen[i] = true
		r.effects++
	}
}

// run 跑完整个流程：崩溃前是一段，崩溃后重启是另一段。
func run(p policy, n, every, crash int) result {
	var r result
	seen := map[int]bool{} // 去重表：假设放在进程外（Redis / MySQL），崩溃后仍然在
	crashed := false       // 崩溃只发生一次，重启后不会在同一条上再崩

	// 一段连续运行，从 start 开始消费，返回是否发生崩溃
	consume := func(start int) bool {
		committed := start - 1
		for i := start; i <= n; {
			batchEnd := i + every - 1
			if batchEnd > n {
				batchEnd = n
			}
			if p.commitFirst {
				committed = batchEnd // 位点先跳到本批末尾
			}
			for ; i <= batchEnd; i++ {
				if i == crash && !crashed && !p.commitFirst {
					apply(i, p, seen, &r) // 处理完这一条，位点还没提交 → 崩
					r.committed, r.applied = committed, i
					return true
				}
				if i == crash && !crashed && p.commitFirst {
					// 位点已经跳到 batchEnd，而 i 还没处理 → 崩
					r.committed, r.applied = committed, i-1
					if committed > r.applied {
						r.lost = committed - r.applied
					}
					return true
				}
				apply(i, p, seen, &r)
			}
			if !p.commitFirst {
				committed = batchEnd
			}
		}
		r.committed = committed
		return false
	}

	if consume(1) {
		crashed = true
		consume(r.committed + 1) // 重启：从 broker 上的位点继续
	}
	return r
}

// overlap 模拟重平衡重叠：同一个去重键同时到达两个消费者。
//
// 两种写法的差别只在"检查"和"写入"之间有没有缝：
//   - 先查再插：两个消费者各查一次（此时表里都没有），然后各写一次 → 都放行；
//   - SETNX / 唯一键：检查与写入是同一个原子操作 → 只有一个放行。
func overlap(rounds int, atomic bool) (bothIn int, extraRows int) {
	key := "evt-1"
	for k := 0; k < rounds; k++ {
		table := map[string]bool{}
		if atomic {
			a := setnx(table, key)
			b := setnx(table, key)
			if a || b {
				extraRows++ // 只有一个消费者写了业务表
			}
			if a && b {
				bothIn++
				extraRows++
			}
			continue
		}
		// 先查再插：两个消费者的"查"都发生在对方的"写"之前
		aSeen, bSeen := table[key], table[key]
		if !aSeen && !bSeen {
			bothIn++
			extraRows += 2 // 两个消费者都写了业务表
		}
		table[key] = true
	}
	return bothIn, extraRows
}

// setnx 返回 true 表示"这个键之前不存在，我占住了"——检查和写入是同一个动作。
func setnx(table map[string]bool, key string) bool {
	if table[key] {
		return false
	}
	table[key] = true
	return true
}

// retry 模拟毒消息：一条永远处理不成功的消息，遇到不同的重试策略。
func retry(n, poisonAt, maxRetry int) (processed, dlq, attempts, blocked int) {
	for i := 1; i <= n; i++ {
		if i != poisonAt {
			processed++
			attempts++
			continue
		}
		if maxRetry == 0 { // 无限重试：分区从此卡死
			blocked = n - poisonAt + 1
			attempts += 3 // 演示只跑 3 次，实际会一直转
			return
		}
		attempts += maxRetry // 试满 maxRetry 次
		dlq++                // 转进死信，位点继续前进
	}
	return
}

func main() {
	fmt.Printf("== 1. %d 条消息、每 %d 条提交一次、处理到第 %d 条时进程被 kill -9 ==\n",
		nMsgs, commitEvery, crashAt)
	fmt.Printf("   （位点停在 %d，重启后第 %d..%d 条会被重新投递）\n\n",
		(crashAt-1)/commitEvery*commitEvery, (crashAt-1)/commitEvery*commitEvery+1, nMsgs)
	fmt.Println(pad("策略", 24) + pad("处理次数", 10) + pad("写业务", 10) +
		pad("重复应用", 10) + pad("去重命中", 10) + pad("丢", 6) + "业务表行数")

	rows := []policy{
		{"A 处理完再提交", false, ""},
		{"B 先提交再处理", true, ""},
		{"C A + 原子去重", false, "atomic"},
		{"D A + 先查再插去重", false, "check-set"},
	}
	for _, p := range rows {
		r := run(p, nMsgs, commitEvery, crashAt)
		fmt.Println(pad(p.name, 24) + pad(fmt.Sprint(r.attempts), 10) +
			pad(fmt.Sprint(r.effects), 10) + pad(fmt.Sprint(r.dups), 10) +
			pad(fmt.Sprint(r.hits), 10) + pad(fmt.Sprint(r.lost), 6) + fmt.Sprint(r.effects))
	}
	fmt.Println()
	fmt.Println("读数：C 的处理次数和 A 一样多（22），但写进业务表的是 20 行——")
	fmt.Println("      重放的 2 条被去重表挡住了，业务效果等于「恰好一次」。")
	fmt.Println("      D 这一行和 C 一样——单进程重放看不出「先查再插」的毛病，")
	fmt.Println("      它的毛病只在两个消费者并发时出现（见第 3 节，以及生产版实测）。")

	fmt.Println()
	fmt.Println("== 2. 重复的上界由「提交间隔」决定，不由运气决定 ==")
	fmt.Println(pad("消息数", 10) + pad("提交间隔", 10) + pad("崩在第几条", 14) +
		pad("处理次数", 10) + pad("重复应用", 10) + "丢")
	cases := [][3]int{
		{1000, 1, 505},
		{1000, 100, 504},
		{1000, 100, 599},
		{1000, 1000, 999},
	}
	for _, c := range cases {
		r := run(policy{name: "A", commitFirst: false}, c[0], c[1], c[2])
		fmt.Println(pad(fmt.Sprint(c[0]), 10) + pad(fmt.Sprint(c[1]), 10) +
			pad(fmt.Sprint(c[2]), 14) + pad(fmt.Sprint(r.attempts), 10) +
			pad(fmt.Sprint(r.dups), 10) + fmt.Sprint(r.lost))
	}
	fmt.Println()
	fmt.Println("读数：提交间隔 100 时，最坏情况重复 99 条（一批的最后一条刚处理完、还没提交）；")
	fmt.Println("      提交间隔 1000（一整批）时，重复 999 条——这条消息会连带后面 998 条一起重放。")

	fmt.Println()
	fmt.Println("== 3. 重平衡重叠：同一条消息被两个消费者同时拿到（20 轮）==")
	fmt.Println(pad("去重表写法", 20) + pad("两个消费者都放行的轮数", 26) + "业务表写入行数（正确值 20）")
	for _, atomic := range []bool{false, true} {
		both, extra := overlap(20, atomic)
		name := "先查再插"
		if atomic {
			name = "SETNX / 唯一键"
		}
		fmt.Println(pad(name, 20) + pad(fmt.Sprint(both), 26) + fmt.Sprint(extra))
	}
	fmt.Println()
	fmt.Println("读数：单线程重放时两者都「对」；一旦两个消费者并发处理同一条消息，")
	fmt.Println("      「先查再插」的检查与写入之间有一条缝，20 轮里 20 轮都被两个消费者同时穿过。")

	fmt.Println()
	fmt.Println("== 4. 毒消息：一条永远处理不成功的消息，卡住整条分区 ==")
	fmt.Println(pad("策略", 30) + pad("处理完", 10) + pad("死信", 10) + pad("总尝试", 10) + "卡住没消费")
	for _, maxRetry := range []int{0, 3} {
		processed, dlq, attempts, blocked := retry(100, 7, maxRetry)
		name := "无限重试"
		if maxRetry > 0 {
			name = fmt.Sprintf("重试上限 %d 次 + 死信", maxRetry)
		}
		fmt.Println(pad(name, 30) + pad(fmt.Sprint(processed), 10) +
			pad(fmt.Sprint(dlq), 10) + pad(fmt.Sprint(attempts), 10) + fmt.Sprint(blocked))
	}
	fmt.Println()
	fmt.Println("读数：同一条坏消息，无限重试时后面 94 条一条都过不去；")
	fmt.Println("      重试 3 次后转死信，后面 94 条正常消费，坏消息进死信等人处理。")

	fmt.Println()
	fmt.Println(strings.Repeat("-", 78))
	fmt.Println("一句话：位点决定「丢还是重」，去重表决定「重了会不会再执行一次」，")
	fmt.Println("        重试上限 + 死信决定「一条坏消息会不会卡死整条分区」。三者缺一，账就对不上。")
}
