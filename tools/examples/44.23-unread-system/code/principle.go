// 44.23 未读数系统 · 原理版（不依赖 Redis / MySQL，go run 即可）
// 演示三种未读方案的核心计算，输入与正文手算一致。
package main

import "fmt"

// 方案一：偏移量。全局只记一个最新 ID，每人只记自己读到哪儿。
func offsetUnread(latestID, seenID int64) int64 {
	if seenID == 0 { // 从未看过的新用户，不让他在一进来就背全部通知
		return 0
	}
	if latestID < seenID {
		return 0 // 容错：数据回退时不显示负数
	}
	return latestID - seenID
}

// 方案二：红点。比较全局打点时间与用户点击时间，返回是否显示。
func showRedDot(globalTS, clickTS int64) bool {
	return globalTS > clickTS
}

// 方案三：快照差。对每个关注对象，用"当前发布数 - 上次快照"，再求和。
func snapshotUnread(cur, snap map[string]int) int {
	total := 0
	for who, c := range cur {
		s := snap[who] // 快照里没有就当 0
		if c > s {
			total += c - s
		}
	}
	return total
}

// 快照取不到时的降级：直接返回 0，而不是把快照当 0 去做差。
// 二者区别很大：当 0 求和会算出 10+9+14=33（假装这些全是新内容）；
// 降级返回 0 是"我不知道你读过多少，干脆告诉你没有未读"——这是设计上接受的近似。
func snapshotUnreadSafe(cur, snap map[string]int, ok bool) int {
	if !ok { // ok=false 代表快照这一层整体取不到（如被 LRU 淘汰/重启丢失）
		return 0
	}
	return snapshotUnread(cur, snap)
}

func main() {
	// 一：系统通知。全局最新 1030，u1001 读到 1024。
	fmt.Println("方案一 偏移量：")
	fmt.Println("  u1001 未读 =", offsetUnread(1030, 1024)) // 期望 6
	fmt.Println("  u1002(新) 未读 =", offsetUnread(1030, 0))  // 期望 0
	fmt.Println("  进页面读到1030 未读 =", offsetUnread(1030, 1030)) // 期望 0

	// 二：红点打点。
	fmt.Println("方案二 红点：")
	fmt.Println("  u1001 显示红点 =", showRedDot(1765612800, 1765610000)) // true
	fmt.Println("  u1002 显示红点 =", showRedDot(1765612800, 1765612900)) // false

	// 三：信息流。关注 B/C/D。
	fmt.Println("方案三 快照差：")
	cur := map[string]int{"B": 10, "C": 8, "D": 14}
	snap := map[string]int{"B": 6, "C": 7, "D": 12}
	fmt.Println("  未读 =", snapshotUnread(cur, snap)) // 期望 (10-6)+(8-7)+(14-12)=7
	cur["C"]++                                       // 发布者 C 再发一条
	fmt.Println("  C 发布+1 后未读 =", snapshotUnread(cur, snap)) // 期望 8

	// 演示"缓存淘汰归零"：快照整体取不到(ok=false)，走降级返回 0。
	fmt.Println("  [快照被LRU淘汰/重启丢失] 取不到快照 → 降级未读 =",
		snapshotUnreadSafe(cur, nil, false)) // 期望 0
	fmt.Println("  对比:若错误地'快照当0'参与求和 → ",
		snapshotUnread(cur, map[string]int{})) // 会是 33，说明降级逻辑不能少
}
