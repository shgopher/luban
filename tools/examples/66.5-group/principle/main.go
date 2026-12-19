package main

// 原理版：不依赖 Redis，用 4 个成员、3 条消息看清群聊写扩散 / 读扩散 / 混合
// 三种策略的命令数、持久化记录数、读放大与幂等重放。
import (
	"fmt"
	"sort"
)

type msg struct {
	seq    int
	online int // 本条消息发送时在线人数（简化为每人 1 台设备）
}

func main() {
	members := []string{"u1", "u2", "u3", "u4"}
	n := len(members)
	msgs := []msg{{1, 2}, {2, 3}, {3, 1}}

	// 收件箱：uid -> seq -> msgID；用 seq 做键，重复扩散自然覆盖
	inbox := make(map[string]map[int]string)
	for _, u := range members {
		inbox[u] = make(map[int]string)
	}

	wCmds, hCmds, rCmds := 0, 0, 0
	wRecords := 0
	for _, m := range msgs {
		w := 1 + n + m.online // 时间线 1 + 全成员收件箱 N + 在线投递
		h := 1 + m.online     // 时间线 1 + 在线投递
		r := 1                // 只写时间线 1 次
		wCmds += w
		hCmds += h
		rCmds += r
		wRecords += 1 + n
		for _, u := range members {
			inbox[u][m.seq] = fmt.Sprintf("m%d", m.seq)
		}
		fmt.Printf("消息 m%d(seq=%d)：在线 %d 人 → W=%d  H=%d  R=%d\n",
			m.seq, m.seq, m.online, w, h, r)
	}
	fmt.Printf("合计：W=%d 条命令 / %d 条持久化记录（%d 时间线 + %d 收件箱指针）\n",
		wCmds, wRecords, len(msgs), n*len(msgs))
	fmt.Printf("      H=%d 条命令 / %d 条持久化记录\n", hCmds, len(msgs))
	fmt.Printf("      R=%d 条命令 / %d 条持久化记录\n", rCmds, len(msgs))

	// 重复扩散 m2：同一个 seq 再写一次，收件箱条数不变
	before := len(inbox["u1"])
	inbox["u1"][2] = "m2-replay"
	after := len(inbox["u1"])
	fmt.Printf("重放 m2 后，u1 收件箱=%v，记录数 %d→%d（同 seq 覆盖，幂等）\n",
		keys(inbox["u1"]), before, after)

	// 上线补齐：每人有 G=3 个群、每群欠 1 条未读
	const groups = 3
	wReads := n
	rReads := n * groups
	fmt.Printf("每人上线补齐（G=%d 个群）：W %d 次读，R %d 次读，读放大=%.1fx\n",
		groups, wReads, rReads, float64(rReads)/float64(wReads))

	// 读水位：u1 读完 seq=2，未读还剩 1 条
	readSeq := 2
	unread := 0
	for seq := range inbox["u1"] {
		if seq > readSeq {
			unread++
		}
	}
	fmt.Printf("u1 读完 seq=%d 后 read_seq=%d，未读=%d 条\n", readSeq, readSeq, unread)
}

func keys(m map[int]string) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
