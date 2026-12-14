package main

import (
	"fmt"
	"hash/fnv"
	"sort"
)

// 第 19 章概论的五笔整数账。只用标准库，不取系统时间、不联网、不用随机数，
// 因此本机与远程输出逐字一致。数字是算例，不是生产阈值。

func fnv32(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

func user(i int) string { return fmt.Sprintf("user:%d", i) }

// [1] 取模分区：换片比例 + 三个具体 key 的落点
func account1() {
	const total = 1000
	moved := 0
	for i := 0; i < total; i++ {
		k := user(i)
		if fnv32(k)%3 != fnv32(k)%4 {
			moved++
		}
	}
	fmt.Printf("[1] 取模 hash(key)%%N：3 片扩到 4 片，%d/%d 个 key 换片 = %.1f%%（理论 3/4=75%%）\n",
		moved, total, float64(moved)/float64(total)*100)
	for _, k := range []string{"user:1", "user:2", "user:3"} {
		fmt.Printf("    %s -> 3片:%d  4片:%d\n", k, fnv32(k)%3, fnv32(k)%4)
	}
}

// ringNode：一致性哈希环上的一点，tok 是环坐标，node 是它代表的物理节点
type ringNode struct {
	tok  uint32
	node int
}

// 顺时针找第一个 tok >= 哈希值的虚拟节点；越过环尾就回绕到 0
func ringLookup(ring []ringNode, h uint32) int {
	i := sort.Search(len(ring), func(i int) bool { return ring[i].tok >= h })
	if i == len(ring) {
		i = 0
	}
	return ring[i].node
}

// [2] 一致性哈希：加一台机器后换主人的比例（每节点 200 个虚拟节点，让 token 铺满环）
func account2() {
	const vnode = 200
	build := func(n int) []ringNode {
		r := make([]ringNode, 0, n*vnode)
		for i := 0; i < n; i++ {
			for j := 0; j < vnode; j++ {
				r = append(r, ringNode{tok: fnv32(fmt.Sprintf("node-%d-v%d", i, j)), node: i})
			}
		}
		sort.Slice(r, func(i, j int) bool { return r[i].tok < r[j].tok })
		return r
	}
	r3, r4 := build(3), build(4)
	const total = 1000
	moved := 0
	for i := 0; i < total; i++ {
		h := fnv32(user(i))
		if ringLookup(r3, h) != ringLookup(r4, h) {
			moved++
		}
	}
	fmt.Printf("[2] 一致性哈希(每节点%d虚节点)：3 扩 4，%d/%d 换主人 = %.1f%%（理论 1/4=25%%）\n",
		vnode, moved, total, float64(moved)/float64(total)*100)
}

// [3] 范围查打几片：范围分区按天切、哈希分区按 user_id 切
func account3() {
	// 范围分区 8 片，每片 3 天；查最近 7 天（第 5~11 天）跨片数
	const perShard = 3
	lo, hi := 5, 11
	first, last := (lo-1)/perShard, (hi-1)/perShard
	fmt.Printf("[3] 范围查最近 7 天：范围分区打 %d 片（每片 %d 天），哈希 hash(user)%%8 打 %d 片（全片扫）\n",
		last-first+1, perShard, 8)
}

// [4] 虚拟节点：每物理节点 v 个 token，看 3 个节点分 3000 个 key 的均衡度
func account4() {
	const total = 3000
	for _, v := range []int{1, 10, 100, 1000} {
		ring := make([]ringNode, 0, 3*v)
		for node := 0; node < 3; node++ {
			for j := 0; j < v; j++ {
				ring = append(ring, ringNode{
					tok:  fnv32(fmt.Sprintf("node-%d-v%d", node, j)),
					node: node,
				})
			}
		}
		sort.Slice(ring, func(i, j int) bool { return ring[i].tok < ring[j].tok })
		var cnt [3]int
		for i := 0; i < total; i++ {
			cnt[ringLookup(ring, fnv32(user(i)))]++
		}
		fmt.Printf("[4] 虚拟节点 v=%4d：3 节点分 %d key = %d/%d/%d，最多/最少 = %.2f\n",
			v, total, cnt[0], cnt[1], cnt[2], float64(max3(cnt))/float64(min3(cnt)))
	}
}

func max3(a [3]int) int {
	m := a[0]
	for _, x := range a {
		if x > m {
			m = x
		}
	}
	return m
}

func min3(a [3]int) int {
	m := a[0]
	for _, x := range a {
		if x < m {
			m = x
		}
	}
	return m
}

// [5] 热点扩容：700 个普通请求均摊 + 300 个打同一个 hot key
func account5() {
	const hot = 300
	const normal = 700
	hotKey := "user:hot"
	// 3 片 / 10 片下，hot key 固定落在一片；普通请求按片数均摊
	h3, h10 := fnv32(hotKey)%3, fnv32(hotKey)%10
	busy3, busy10 := hot+normal/3, hot+normal/10
	fmt.Printf("[5] 热点扩容：%d 普通请求 + %d 个打 user:hot；3 片时第 %d 片约 %d 次，10 片时第 %d 片约 %d 次\n",
		normal, hot, h3, busy3, h10, busy10)
	fmt.Printf("    总量 1000 不变，热点那片仍至少 %d 次——扩容摊薄普通流量，摊不薄集中\n", hot)
}

func main() {
	account1()
	account2()
	account3()
	account4()
	account5()
}
