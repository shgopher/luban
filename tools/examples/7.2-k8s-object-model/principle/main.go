// 7.2 原理版：把对象模型的三条硬语义缩成能手算的账。
// 不装 Kubernetes、不用随机数：输入写死，两端输出逐字一致。
package main

import "fmt"

type pod struct {
	name  string
	owned bool // 是否由控制器创建；手写的 Pod 标签匹配也会被认领
}

// 账1：ReplicaSet 按 selector 数 Pod，认领后按期望副本数收敛。
// 超配时优先删手写的（无 ownerReferences），再删自己创建的最后几个。
func rsReconcile(pods []pod, want int) (after, deleted []string) {
	for len(pods) > want {
		victim := len(pods) - 1
		for i, p := range pods {
			if !p.owned {
				victim = i
				break
			}
		}
		deleted = append(deleted, pods[victim].name)
		pods = append(pods[:victim], pods[victim+1:]...)
	}
	for _, p := range pods {
		after = append(after, p.name)
	}
	for i := len(after); i < want; i++ {
		name := fmt.Sprintf("web-%d", i)
		after = append(after, name)
	}
	return after, deleted
}

// 账2：generation 是用户写到 spec 的第几版，observedGeneration 是控制器处理到第几版。
// 两者不等 = 控制器还没跟上，此时改配置没生效不是配置的错。
func converged(gen, observed int) string {
	if observed < gen {
		return "还在收敛"
	}
	return "已生效"
}

// 账3：Job 每轮按差额补 Pod，active（正在跑）不得超过 parallelism。
func jobStep(active, succeeded, completions, parallelism int) int {
	need := completions - active - succeeded
	if room := parallelism - active; need > room {
		need = room
	}
	if need < 0 {
		need = 0
	}
	return need
}

func main() {
	fmt.Println("账1 期望 3 副本：1 个手写 Pod 被认领，超配先删它")
	pods := []pod{{"web-0", true}, {"web-1", true}, {"web-2", true}, {"web-debug", false}}
	after, deleted := rsReconcile(pods, 3)
	fmt.Printf("输入 4 个：web-0 web-1 web-2 web-debug（最后 1 个手写、标签匹配）\n")
	fmt.Printf("删除 %d 个：%v\n", len(deleted), deleted)
	fmt.Printf("保留 %d 个：%v\n", len(after), after)
	after2, d2 := rsReconcile([]pod{{"web-0", true}}, 3)
	fmt.Printf("只剩 1 个 web-0 → 补 %d 个：%v；删除 %v\n\n", len(after2)-1, after2, d2)

	fmt.Println("账2 generation 与 observedGeneration")
	for _, pair := range [][2]int{{3, 2}, {3, 3}, {5, 3}, {5, 5}} {
		fmt.Printf("generation=%d observedGeneration=%d → %s\n", pair[0], pair[1], converged(pair[0], pair[1]))
	}
	fmt.Println()

	fmt.Println("账3 completions=4 parallelism=2：每轮先完成 1 个，再按差额补位")
	active, succeeded := 0, 0
	for round := 1; round <= 6; round++ {
		done := ""
		if active > 0 && succeeded < 4 {
			active--
			succeeded++
			done = "完成 1 个"
		}
		n := jobStep(active, succeeded, 4, 2)
		active += n
		fmt.Printf("round %d %s → 补 %d → active=%d succeeded=%d\n", round, done, n, active, succeeded)
		if active == 0 && succeeded == 4 {
			break
		}
	}
	fmt.Printf("最终 succeeded=%d active=%d：completions 才是目标，parallelism 只封顶在 2\n", succeeded, active)
}
