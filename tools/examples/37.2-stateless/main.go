// 37.2 的三笔账：滚动重启要踢多少人、扩容要搬多少会话、JWT 吊销窗口有多大。
// 数字全部由代码算出，正文与 output 逐行对应。用法：go run .
package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
)

const (
	nodes    = 20
	sessions = 100_000
)

type point struct {
	hash uint32
	node int
}

// ring：把每个节点放 200 个虚拟节点到哈希环上，减少扩缩容时迁移的键数。
func ring(nodeCount int) []point {
	var pts []point
	for n := 0; n < nodeCount; n++ {
		for v := 0; v < 200; v++ {
			h := fnv.New32a()
			fmt.Fprintf(h, "node-%d-vnode-%d", n, v)
			pts = append(pts, point{h.Sum32(), n})
		}
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].hash < pts[j].hash })
	return pts
}

func hashKey(key string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(key))
	return h.Sum32()
}

// owner：键落在环上顺时针遇到的第一个虚拟节点上（取不到就绕回 0）。
func owner(pts []point, k uint32) int {
	i := sort.Search(len(pts), func(i int) bool { return pts[i].hash >= k })
	if i == len(pts) {
		i = 0
	}
	return pts[i].node
}

// remapRate：节点数从 from 变到 to 时，有多少比例的键换了主人。
func remapRate(from, to int) float64 {
	oldRing, newRing := ring(from), ring(to)
	changed := 0
	for i := 0; i < 20000; i++ {
		k := hashKey(fmt.Sprintf("session-%d", i))
		if owner(oldRing, k) != owner(newRing, k) {
			changed++
		}
	}
	return float64(changed) / 20000 * 100
}

func main() {
	// ① 单台宕机：那台上的会话全丢。
	fmt.Printf("① 单台宕机（%d 台，会话在内存 + 粘性）：丢 %.0f 人 / %d 人 = %.0f%%\n",
		nodes, float64(sessions/nodes), sessions, 100.0/nodes)

	// ② 滚动重启：20 台每台重启恰好一次，每台上的会话都被重启一次 → 100%。
	//    注意：逐台重启会把每一台都重启一遍，不是「随机挑 20 次」。
	rolling := 100.0
	fmt.Printf("② 滚动重启（逐台、%d 台都重启一遍）：%.0f%%，约 %d 人至少被踢一次\n",
		nodes, rolling, sessions)

	// ③ 随机重启 20 次（每次随机挑一台，可能重复）：这才是 1-(1-1/20)^20。
	randomOnce := 1 - math.Pow(1-1.0/nodes, nodes)
	fmt.Printf("③ 随机重启 %d 次（每次随机挑一台，可重复）：%.1f%%，约 %.0f 人至少被踢一次\n",
		nodes, randomOnce*100, randomOnce*sessions)
	fmt.Printf("   换成 Redis 集中会话：三种重启都 0 人受影响\n")

	// ④ 扩容 10 → 12：取模 vs 一致性哈希。
	modChanged := 0
	for i := 0; i < 20000; i++ {
		if i%10 != i%12 {
			modChanged++
		}
	}
	modRate := float64(modChanged) / 20000 * 100
	fmt.Printf("④ 扩容 10 → 12 台：取模重映射 %.1f%%，一致性哈希 %.1f%%（理想 %.1f%% = 2/12）\n",
		modRate, remapRate(10, 12), 200.0/12)

	// ⑤ JWT：没有会话丢失，但吊销只能等过期。
	ttlMin, revoked, perMin := 15.0, 1000.0, 10.0
	fmt.Printf("⑤ JWT 无状态：会话丢失 0 人，但封禁后旧 token 最长仍有效 %.0f 分钟\n", ttlMin)
	fmt.Printf("   %.0f 个已封禁 token × 每个每分钟 %.0f 次 × %.0f 分钟 ≈ %.0f 次带作废 token 通过\n",
		revoked, perMin, ttlMin, revoked*perMin*ttlMin)
}
