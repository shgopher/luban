package main

import (
	"fmt"
	"sort"
)

// Bully 的判定规则：在一组还活着、彼此能通信的节点里，编号最大者当选。
func bullyLeader(ids []int) int {
	leader := -1
	for _, id := range ids {
		if id > leader {
			leader = id
		}
	}
	return leader
}

// 所有节点同时发起时，每个节点都向所有编号更大的节点发 Election。
func bullyElectionMessages(ids []int) int {
	total := 0
	for _, id := range ids {
		for _, other := range ids {
			if other > id {
				total++
			}
		}
	}
	return total
}

// 多数派：N 个投票者里至少 floor(N/2)+1 个。两个多数派必然相交。
func quorum(n int) int { return n/2 + 1 }

func intersect(a, b []int) []int {
	set := make(map[int]bool, len(a))
	for _, x := range a {
		set[x] = true
	}
	out := []int{}
	for _, x := range b {
		if set[x] {
			out = append(out, x)
		}
	}
	sort.Ints(out)
	return out
}

func main() {
	all := []int{1, 2, 3, 4, 5}

	fmt.Println("=== 场景A：Bully 正常收敛（5 节点，编号最大者当选）===")
	fmt.Printf("  存活节点：%v\n", all)
	fmt.Printf("  当选 leader：%d\n", bullyLeader(all))
	fmt.Printf("  同时发起的 Election 消息：%d 条（n(n-1)/2）\n", bullyElectionMessages(all))
	fmt.Println("  判定：消息量随节点数平方增长，这是 Bully 的代价")

	fmt.Println()
	fmt.Println("=== 场景B：Bully 网络分区（5 节点切成 {1,2,3} 与 {4,5}）===")
	left, right := []int{1, 2, 3}, []int{4, 5}
	fmt.Printf("  左分区 %v 选出的 leader：%d\n", left, bullyLeader(left))
	fmt.Printf("  右分区 %v 选出的 leader：%d\n", right, bullyLeader(right))
	fmt.Println("  判定：两侧都满足本地的“最大者当选”，于是出现两个 leader（脑裂）")

	fmt.Println()
	fmt.Println("=== 场景C：多数派门槛与相交（5 节点，需 3 票）===")
	q := quorum(len(all))
	majorityA, minority := []int{1, 2, 3}, []int{4, 5}
	majorityB := []int{3, 4, 5}
	fmt.Printf("  多数派门槛：%d/5\n", q)
	fmt.Printf("  %v 能选出 leader：%v\n", majorityA, len(majorityA) >= q)
	fmt.Printf("  %v 能选出 leader：%v\n", minority, len(minority) >= q)
	fmt.Printf("  两个多数派 %v 与 %v 的交集：%v\n", majorityA, majorityB, intersect(majorityA, majorityB))
	fmt.Println("  判定：少数派凑不够票；任意两个多数派至少共用一名投票者")
}
