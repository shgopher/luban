package main

import "fmt"

type cell struct {
	value   int
	version int
}

func merge(a, b [2]int) [2]int {
	out := a
	for i := range b {
		if b[i] > out[i] {
			out[i] = b[i]
		}
	}
	return out
}

func main() {
	// 场景 1：两个写者基于同一旧值各 +1。
	base := cell{value: 0, version: 0}
	a := base
	a.value = base.value + 1
	b := base
	b.value = base.value + 1 // 读到的是 version=0 的旧值
	fmt.Printf("丢失更新：A、B 各 +1，都基于 0 → 最终 %d，丢了 1 次\n", b.value)

	// 场景 2：提交时核对版本；B 失败一次，重读后再写。
	a = base
	a.value++
	a.version++
	b = base
	retries := 0
	if b.version != a.version {
		retries++
		b = a
		b.value++
		b.version++
	}
	fmt.Printf("版本核对：最终 %d，重试 %d 次\n", b.value, retries)

	// 场景 3：读按快照挑版本，只认提交时刻不超过快照点的最后一版。
	commits := []struct{ at, value int }{{0, 1}, {5, 2}}
	visible := func(t int) int {
		got := 0
		for _, c := range commits {
			if c.at <= t {
				got = c.value
			}
		}
		return got
	}
	fmt.Printf("快照：t=3 读 %d，t=6 读 %d\n", visible(3), visible(6))

	// 场景 4：同一幂等键只让首次请求产生副作用，重放拿到首次结果。
	seen := map[string]int{}
	balance := 100
	apply := func(key string) string {
		if result, ok := seen[key]; ok {
			return fmt.Sprintf("重复请求 %s：余额仍是 %d，不再扣款", key, result)
		}
		balance -= 10
		seen[key] = balance
		return fmt.Sprintf("首次请求 %s：余额 %d", key, balance)
	}
	fmt.Println(apply("k1"))
	fmt.Println(apply("k1"))
	fmt.Printf("幂等：扣款 1 次，余额 %d\n", balance)

	// 场景 5：各进程先记自己的账，再把在途消息单独记下来。
	p0, p1, p2, inflight := 100, 30, 5, 15
	fmt.Printf("分布式快照：%d+%d+%d+在途%d=%d（只抄三个进程会少 15）\n",
		p0, p1, p2, inflight, p0+p1+p2+inflight)

	// 场景 6：计数器按副本逐槽取最大值，合的顺序和次数都不影响结果。
	r0, r1 := [2]int{1, 0}, [2]int{0, 2}
	m1, m2 := merge(r0, r1), merge(r1, r0)
	again := merge(m1, r1)
	fmt.Printf("CRDT：先合 R0/R1 得 [%d %d]，反序得 [%d %d]，重复合并后 [%d %d]，合计 %d\n",
		m1[0], m1[1], m2[0], m2[1], again[0], again[1], again[0]+again[1])
}
