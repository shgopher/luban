package main

import (
	"fmt"
	"math"
	"sort"
)

const shards = 16

func hash(s string) uint64 { // FNV-1a，仅用于演示确定性分布
	var h uint64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func shardOf(key string) int { return int(hash(key) % shards) }

func report(name string, load [shards]float64, total float64) {
	max, min := 0.0, math.MaxFloat64
	for _, v := range load {
		if v > max {
			max = v
		}
		if v < min {
			min = v
		}
	}
	fmt.Printf("%-28s 最大/平均 %.2f   最小/平均 %.2f   最大分片占比 %.1f%%\n",
		name, max/(total/shards), min/(total/shards), max/total*100)
}

func main() {
	// 0) key 数量：100 万个 user_id 均匀哈希到 16 片
	var keys [shards]float64
	for i := 0; i < 1000000; i++ {
		keys[shardOf(fmt.Sprintf("user-%d", i))]++
	}
	report("哈希分片（key 数量）", keys, 1000000)

	// 1) 请求负载：Zipf 长尾，抽样 20 万次
	const users = 10000
	requests := 200000
	cum := make([]float64, users)
	sum := 0.0
	for i := 0; i < users; i++ {
		sum += 1 / math.Pow(float64(i+1), 1.1)
		cum[i] = sum
	}
	seed := uint64(12345)
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>11) / float64(1<<53)
	}
	var load [shards]float64
	for i := 0; i < requests; i++ {
		u := sort.SearchFloat64s(cum, next()*sum)
		load[shardOf(fmt.Sprintf("user-%d", u))]++
	}
	report("按 user_id 哈希（长尾请求）", load, float64(requests))

	// 2) 超级热点：40% 请求集中到一个用户
	var hot [shards]float64
	for i := 0; i < requests; i++ {
		var key string
		if next() < 0.4 {
			key = "user-0"
		} else {
			u := sort.SearchFloat64s(cum, next()*sum)
			key = fmt.Sprintf("user-%d", u)
		}
		hot[shardOf(key)]++
	}
	report("热点用户占 40%", hot, float64(requests))

	// 3) 打散热点：把热点 key 拆成 16 个带盐的子键
	var salted [shards]float64
	for i := 0; i < requests; i++ {
		if next() < 0.4 {
			salted[shardOf(fmt.Sprintf("user-0#%d", int(next()*16)))]++
		} else {
			u := sort.SearchFloat64s(cum, next()*sum)
			salted[shardOf(fmt.Sprintf("user-%d", u))]++
		}
	}
	report("热点拆 16 份（加盐）", salted, float64(requests))

	// 4) 单调 ID 按范围分区：1 万次连续插入全落在当前范围
	var window [shards]float64
	for id := 999000; id < 1000000; id++ {
		window[(id/62500)%shards]++
	}
	report("单调 ID 范围分区（写窗口）", window, 1000)
}
