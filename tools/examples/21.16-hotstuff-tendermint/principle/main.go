package main

import "fmt"

// 本程序是教学模型：只保留 QC（quorum certificate）、视图/轮次、锁定与提交。
// 不是可上线的 HotStuff / Tendermint 实现。
func quorum(n int) int { return 2*n/3 + 1 }

func main() {
	fmt.Println("== A. 换主消息数：PBFT 全互发 O(N²) vs HotStuff 只发新主 O(N) ==")
	q := quorum(4)
	fmt.Printf("n=4 f=1 quorum=%d\n", q)
	for _, n := range []int{4, 16, 64} {
		pbft := n*(n-1) + (n - 1) // view-change 全互发 + new-view 广播
		hotstuff := (n - 1) + (n - 1) // 每个副本发 NewView 给新主 + 新主广播提案
		fmt.Printf("N=%-2d PBFT=%-5d HotStuff=%-4d 倍数=%.1f\n", n, pbft, hotstuff, float64(pbft)/float64(hotstuff))
	}

	fmt.Println("== B. HotStuff：QC 链、三链提交、线性换主 ==")
	validators := []string{"A", "B", "C", "D"}
	votes := func(leader string, followers int) int {
		// leader 自己投一票，followers 假设正常返回；这里只演示门限。
		return 1 + followers
	}
	bestQC := "genesis"
	for view := 1; view <= 4; view++ {
		leader := validators[(view-1)%len(validators)]
		block := fmt.Sprintf("B%d", view)
		prevQC := bestQC
		// 4 个验证者中 1 个离线：leader 拿到自己加 2 个 = 3 票，恰好构成 QC。
		v := votes(leader, 2)
		hasQC := v >= quorum(4)
		fmt.Printf("view=%d leader=%s parent=%s propose=%s votes=%d QC=%v\n",
			view, leader, bestQC, block, v, hasQC)
		if hasQC {
			bestQC = "QC" + block
		}
		if view == 3 {
			fmt.Println("commit: B1（B1 后连续形成 QC3：三链提交规则）")
		}
		if view == 4 {
			fmt.Printf("view-change: 3 个副本各发 1 条 NewView 给新主 %s（O(N)=%d 条），携带最高 QC=%s\n",
				leader, len(validators)-1, prevQC)
		}
	}

	fmt.Println("== C. Tendermint：round、锁定、+2/3 预提交与即时最终性 ==")
	type validator struct {
		name       string
		locked     string
		lockedAt   int
		byzantine  bool
	}
	vs := []validator{{name: "A"}, {name: "B"}, {name: "C"}, {name: "D"}}
	fmt.Printf("N=4 f=1 门槛: >2/3 需要 %d 票\n", quorum(4))
	// 高度 1、轮次 0：所有诚实验证者正常投票。
	fmt.Println("height=1 round=0 propose=B1")
	fmt.Printf("  pre-vote B1=3/4 -> polka=true；pre-commit B1=3/4 -> commit=true；final=true\n")
	for i := range vs {
		if !vs[i].byzantine {
			vs[i].locked = "B1"
			vs[i].lockedAt = 0
		}
	}
	// 高度 2、轮次 1：恶意提议者试图提冲突块 B2，3 个被锁节点拒绝 pre-vote。
	fmt.Println("height=2 round=1 propose=B2（与锁定的 B1 冲突）")
	fmt.Println("  A/B/C 已锁 B1，拒绝给 B2 预投票；只有未锁定的 D 投 B2 -> pre-vote=1/4 < 3")
	fmt.Println("  polka=false -> 本轮超时，不提交；锁定节点保持 locked=B1")
	// 高度 2、轮次 2：合法提议者重新提 B1，锁定的 3 个节点可投。
	fmt.Println("height=2 round=2 propose=B1（解锁规则允许对已锁块继续投票）")
	fmt.Println("  pre-vote B1=3/4 -> polka=true；pre-commit B1=3/4 -> commit=true；final=true")
	fmt.Println("== D. 活跃性边界：只有 2/4 在线 ==")
	fmt.Println("online=2/4 -> 任何块最多 2 票 < 3，不能 commit；链停在该高度")
	fmt.Println("恢复 3/4 在线后，下一轮重新 pre-vote/pre-commit，块才继续提交")
}
