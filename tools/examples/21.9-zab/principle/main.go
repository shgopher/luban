package main

import "fmt"

type zxid struct {
	epoch   uint32
	counter uint32
}

func (z zxid) String() string {
	return fmt.Sprintf("(e=%d,c=%d)", z.epoch, z.counter)
}

// cmpZxid 分段比较：先比 epoch，相等再比 counter。返回 1/0/-1。
func cmpZxid(a, b zxid) int {
	if a.epoch != b.epoch {
		if a.epoch > b.epoch {
			return 1
		}
		return -1
	}
	if a.counter > b.counter {
		return 1
	}
	if a.counter < b.counter {
		return -1
	}
	return 0
}

// fullCmp 把 zxid 拼成 64 位整数整体比较，验证与分段比较等价。
func fullCmp(a, b zxid) int {
	fa := uint64(a.epoch)<<32 | uint64(a.counter)
	fb := uint64(b.epoch)<<32 | uint64(b.counter)
	if fa > fb {
		return 1
	}
	if fa < fb {
		return -1
	}
	return 0
}

func sign(c int) string {
	if c > 0 {
		return "前者大"
	}
	if c < 0 {
		return "后者大"
	}
	return "相等"
}

// recoverAction 恢复三分支判定。historyAligned 表示两者在重叠区间内逐条一致。
func recoverAction(leader, follower zxid, historyAligned bool) string {
	if int(leader.epoch)-int(follower.epoch) >= 2 {
		return "SNAP"
	}
	c := cmpZxid(leader, follower)
	if c < 0 {
		return "TRUNC"
	}
	if c > 0 && historyAligned {
		return "DIFF"
	}
	return "NOOP"
}

// isPrefix 检查 short 是否为 long 的前缀（逐条相等且更长者包含它）。
func isPrefix(short, long []zxid) bool {
	if len(short) > len(long) {
		return false
	}
	for i := range short {
		if short[i] != long[i] {
			return false
		}
	}
	return true
}

func scenarioA() {
	fmt.Println("=== 场景A：zxid 比较（epoch 高位 vs 整体数值）===")
	cases := [][2]zxid{
		{{5, 3}, {5, 9}},
		{{5, 999}, {6, 0}},
		{{4, 7}, {4, 7}},
	}
	for _, c := range cases {
		s := sign(cmpZxid(c[0], c[1]))
		f := sign(fullCmp(c[0], c[1]))
		tag := "一致"
		if s != f {
			tag = "不一致"
		}
		extra := ""
		if c[0].epoch == 5 && c[0].counter == 999 {
			extra = "（新任第0条 > 旧任第999条）"
		}
		fmt.Printf("  (%d,%d) vs (%d,%d) → 分段:%s / 整体:%s → %s%s\n",
			c[0].epoch, c[0].counter, c[1].epoch, c[1].counter, s, f, tag, extra)
	}
	fmt.Println("  epoch 高位保证：换任后 counter 归零也不会让新事务编号变小")
	fmt.Println()
}

func scenarioB() {
	fmt.Println("=== 场景B：广播提交判定（3 节点，需 2 票 ACK）===")
	type w struct {
		z    zxid
		ack  int
	}
	writes := []w{{zxid{6, 11}, 2}, {zxid{6, 12}, 1}}
	for _, x := range writes {
		if x.ack >= 2 {
			fmt.Printf("  写 (%d,%d)：ACK=%d/3 → COMMIT，事务生效\n", x.z.epoch, x.z.counter, x.ack)
		} else {
			fmt.Printf("  写 (%d,%d)：ACK=%d/3 → 未提交，留在日志里等恢复时 TRUNC\n", x.z.epoch, x.z.counter, x.ack)
		}
	}
	fmt.Println("  已提交 (6,11) 的新 leader 判定：保留")
	fmt.Println()
}

func scenarioC() {
	fmt.Println("=== 场景C：恢复三分支判定（leader lastZxid=(6,10)）===")
	leader := zxid{6, 10}
	type f struct {
		z      zxid
		aligned bool
	}
	followers := []f{{zxid{6, 7}, true}, {zxid{6, 14}, false}, {zxid{3, 4}, false}}
	for _, x := range followers {
		act := recoverAction(leader, x.z, x.aligned)
		detail := ""
		switch act {
		case "DIFF":
			detail = "补 (6,8)(6,9)(6,10)"
		case "TRUNC":
			detail = "截到 (6,10)"
		case "SNAP":
			detail = "发快照"
		}
		fmt.Printf("  follower=(%d,%d) → %-6s %s\n", x.z.epoch, x.z.counter, act, detail)
	}
	fmt.Println()
}

func scenarioD() {
	fmt.Println("=== 场景D：前缀性质检查 ===")
	A := []zxid{{6, 7}, {6, 8}, {6, 9}}
	B := []zxid{{6, 7}, {6, 8}}
	C := []zxid{{6, 7}, {6, 9}}
	fmt.Printf("  A=[(6,7),(6,8),(6,9)]  B=[(6,7),(6,8)]      → B 是 A 的前缀：%t\n", isPrefix(B, A))
	fmt.Printf("  C=[(6,7),(6,9)]        A=[(6,7),(6,8),(6,9)] → 中间不同，是 A 的前缀：%t\n", isPrefix(C, A))
}

func main() {
	scenarioA()
	scenarioB()
	scenarioC()
	scenarioD()
}
