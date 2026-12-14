// 19.3 范围分区·原理版：路由表 + 二分定位 + 范围扫描 + 分裂 + 写入集中。
// 无外部依赖、无随机数，输出逐字可比对。
package main

import (
	"fmt"
	"sort"
)

// bounds 是升序边界数组：bounds[i] 是第 i 片的起点，最后一片延伸到 +∞。
// 这里手工设定 4 片：[0,25万) [25万,50万) [50万,75万) [75万,+∞)。
var bounds = []int{0, 250000, 500000, 750000}

// shardOf 返回 key 所在分片：最大的 i 满足 bounds[i] <= key。
func shardOf(key int) int {
	return sort.Search(len(bounds), func(i int) bool { return bounds[i] > key }) - 1
}

// scanShards 返回半开区间 [lo, hi) 需要扫描的分片编号。
func scanShards(lo, hi int) []int {
	out := []int{}
	for s := shardOf(lo); s < len(bounds) && bounds[s] < hi; s++ {
		out = append(out, s)
	}
	if lo >= hi {
		return nil
	}
	return out
}

func printTable(tag string) {
	fmt.Println(tag)
	for i, b := range bounds {
		up := "+inf"
		if i+1 < len(bounds) {
			up = fmt.Sprintf("%d", bounds[i+1])
		}
		fmt.Printf("  shard %d: [%d, %s)\n", i, b, up)
	}
}

func main() {
	printTable("=== 路由表（4 片）===")

	fmt.Println("\n=== 点查：二分定位 ===")
	for _, k := range []int{0, 249999, 250000, 499999, 900000} {
		fmt.Printf("  key=%d -> shard %d\n", k, shardOf(k))
	}

	fmt.Println("\n=== 范围查：[lo, hi) 扫哪几片 ===")
	for _, r := range [][2]int{{100000, 300000}, {600000, 900000}, {200000, 210000}} {
		fmt.Printf("  [%d, %d) -> 扫分片 %v\n", r[0], r[1], scanShards(r[0], r[1]))
	}

	fmt.Println("\n=== 分裂 shard 1：[25万,50万) 一分为二 ===")
	bounds = []int{0, 250000, 375000, 500000, 750000}
	printTable("  分裂后路由表")
	fmt.Printf("  key=400000 分裂前在 shard 1；分裂后在 shard %d\n", shardOf(400000))

	fmt.Println("\n=== 写入分布：单调键 vs 加盐（用回分裂前的 4 片表）===")
	bounds = []int{0, 250000, 500000, 750000}
	var plain, salted [4]int
	for k := 900000; k < 910000; k++ {
		plain[shardOf(k)]++
		salted[k%4]++
	}
	fmt.Printf("  连续 1 万次单调写（900000..909999）：%v\n", plain)
	fmt.Printf("  同样 1 万次写，用 key%%4 加盐：%v\n", salted)
}
