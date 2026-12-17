package main

import "fmt"

// 固定种子的 LCG：不依赖 math/rand 的实现细节，任何机器输出一致。
type lcg struct{ s uint64 }

func (r *lcg) next(n int) int {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return int((r.s >> 33) % uint64(n))
}

// 每个节点固定一份邻居表，避免每轮重新抽样的偶然波动。
func neighbors(n, fanout int) [][]int {
	r := &lcg{s: 7}
	out := make([][]int, n)
	for i := 0; i < n; i++ {
		// 先保底连成环，保证图连通；剩余 fanout-1 条边随机抽。
		seen := map[int]bool{i: true, (i + 1) % n: true}
		out[i] = append(out[i], (i+1)%n)
		for len(out[i]) < fanout {
			j := r.next(n)
			if !seen[j] {
				seen[j] = true
				out[i] = append(out[i], j)
			}
		}
	}
	return out
}

func allInformed(informed []bool) bool {
	for _, ok := range informed {
		if !ok {
			return false
		}
	}
	return true
}

// 返回轮数、消息数、最终覆盖节点数。
func pushRumor(n, fanout int, dedup bool, ttl int) (rounds, msgs, covered int) {
	nb := neighbors(n, fanout)
	informed := make([]bool, n)
	hops := make([]int, n)
	informed[0] = true
	frontier := []int{0}
	for len(frontier) > 0 && rounds < 200 {
		rounds++
		nextMap := map[int]int{}
		for _, u := range frontier {
			if ttl > 0 && hops[u] >= ttl {
				continue // 老化：超过跳数上限不再转发
			}
			for _, v := range nb[u] {
				msgs++
				if dedup && informed[v] {
					continue // 重复抑制：已收到的节点不再转发同一条 rumor
				}
				if !informed[v] {
					informed[v] = true
					hops[v] = hops[u] + 1
					nextMap[v] = hops[v]
				} else if !dedup {
					nextMap[v] = hops[u] + 1
				}
			}
		}
		frontier = frontier[:0]
		for v := range nextMap {
			frontier = append(frontier, v)
		}
	}
	for _, ok := range informed {
		if ok {
			covered++
		}
	}
	return rounds, msgs, covered
}

func pull(n int) (rounds, msgs int) {
	r := &lcg{s: 11}
	informed := make([]bool, n)
	informed[0] = true
	for rounds = 0; rounds < 200 && !allInformed(informed); rounds++ {
		for i := 0; i < n; i++ {
			if informed[i] {
				continue
			}
			v := r.next(n)
			msgs++ // pull 请求：带上自己的版本号/摘要
			msgs++ // 对端回摘要或新值
			if informed[v] {
				informed[i] = true
			}
		}
	}
	return rounds, msgs
}

func pushPull(n, fanout int) (rounds, msgs int) {
	nb := neighbors(n, fanout)
	informed := make([]bool, n)
	informed[0] = true
	for rounds = 0; rounds < 200 && !allInformed(informed); rounds++ {
		next := append([]bool(nil), informed...) // 一轮只看轮初状态，轮内不连锁扩散
		for i := 0; i < n; i++ {
			for _, v := range nb[i] {
				msgs += 2 // 每轮每个节点向 fanout 个邻居发 digest 并收响应
				if informed[v] && !informed[i] {
					next[i] = true
				}
				if informed[i] && !informed[v] {
					next[v] = true
				}
			}
		}
		informed = next
	}
	return rounds, msgs
}

func main() {
	n := 100
	fmt.Println("== A. push rumor：fanout 与去重/老化 ==")
	for _, fanout := range []int{2, 3, 4} {
		r, m, c := pushRumor(n, fanout, true, 0)
		fmt.Printf("push fanout=%d dedup=true  rounds=%d msgs=%d covered=%d/100\n", fanout, r, m, c)
	}
	for _, ttl := range []int{1, 2, 4, 8} {
		r, m, c := pushRumor(n, 3, true, ttl)
		fmt.Printf("push fanout=3 ttl=%d  rounds=%d msgs=%d covered=%d/100\n", ttl, r, m, c)
	}
	r, m, c := pushRumor(n, 3, false, 0)
	fmt.Printf("push fanout=3 dedup=false rounds=%d msgs=%d covered=%d/100 (重复转发)\n", r, m, c)

	fmt.Println("== B. pull：每轮未收到者随机向 1 个邻居拉摘要 ==")
	r, m = pull(n)
	fmt.Printf("pull fanout=1 rounds=%d msgs=%d\n", r, m)

	fmt.Println("== C. push-pull：每轮交换摘要，双向补齐 ==")
	r, m = pushPull(n, 3)
	fmt.Printf("push-pull fanout=3 rounds=%d msgs=%d\n", r, m)

	fmt.Println("== D. 双向数据：A 有新 k1，B 有新 k2，只有 A 主动联系 B 一次 ==")
	type state struct{ k1, k2 bool }
	a := state{k1: true}
	b := state{k2: true}
	fmt.Printf("初始：A=%v B=%v\n", a, b)
	// push：A 只把本地新值推给 B，不顺便问 B 有什么。
	pushA, pushB := a, b
	pushB.k1 = pushB.k1 || pushA.k1
	fmt.Printf("push 1 轮后：A=%v B=%v（B 收到了 k1，但 A 没问 B 的 k2）\n", pushA, pushB)
	// pull：A 发自己的摘要，B 把 A 缺的 k2 回给 A；B 不反问 A。
	pullA, pullB := a, b
	pullA.k2 = pullA.k2 || pullB.k2
	fmt.Printf("pull 1 轮后：A=%v B=%v（A 收到了 k2，但 B 没收到 k1）\n", pullA, pullB)
	// push-pull：摘要一来一回，双方都补齐。
	ppA, ppB := a, b
	ppB.k1 = ppB.k1 || ppA.k1
	ppA.k2 = ppA.k2 || ppB.k2
	fmt.Printf("push-pull 1 轮后：A=%v B=%v（两条都要，双向补齐）\n", ppA, ppB)
}
