// 48.3 分布式锁 · 算一笔账：TTL 拉长，能不能消除双持有
//
// 模型：A 拿锁后工作 2 秒，中途恰好一次暂停（GC / STW / VM 迁移 / 网络分区）。
// 暂停分布：99% 在 0–200ms，1% 在 1–30s。
// B 在租约到期那一刻拿锁，1 秒后写入。
// A 的写发生在「工作结束 + 暂停」时刻，也就是 2 + pause。
//
// 四个数，回答四个不同的问题：
//
//	lostLease  A 的写在租约过期之后才落地（锁已经不管用了）
//	overlap    A 落地时 B 已经拿到锁（双持有窗口）
//	fenced     A 的写比 B 晚 → 存储能拒（token 更小）
//	silent     A 的写比 B 早 → 存储收下了，随后被 B 覆盖（fencing 管不了）
package main

import (
	"fmt"
	"math/rand"
)

func pause(r *rand.Rand) float64 {
	if r.Float64() < 0.99 {
		return r.Float64() * 0.2
	}
	return 1 + r.Float64()*29
}

func run(ttl float64, trials int) (lost, overlap, fenced, silent int) {
	r := rand.New(rand.NewSource(42))
	for i := 0; i < trials; i++ {
		start := r.Float64() * 2.0 // 暂停发生在工作区间里的随机时刻
		p := pause(r)
		finish := 2.0 + p // 暂停期间工作不推进
		if finish > ttl {
			lost++
		}
		if start+p > ttl && finish > ttl { // 到 TTL 时 A 还在暂停，B 才可能拿锁
			overlap++
			if finish > ttl+1.0 { // B 在 ttl+1 写入，A 更晚
				fenced++
			} else {
				silent++
			}
		}
	}
	return
}

func main() {
	const trials = 200000
	fmt.Printf("%-4s %-14s %-14s %-14s %-14s\n", "TTL", "租约先过期", "双持有窗口", "被 fence 拒", "静默丢更新")
	for _, ttl := range []float64{5, 10, 30} {
		l, o, f, s := run(ttl, trials)
		pct := func(n int) string { return fmt.Sprintf("%.2f%%", float64(n)*100/trials) }
		fmt.Printf("%-4.0f %-14s %-14s %-14s %-14s\n", ttl, pct(l), pct(o), pct(f), pct(s))
	}
	fmt.Println("\nfenced + silent 应当等于 overlap（同一批样本的两种结局）")
}
