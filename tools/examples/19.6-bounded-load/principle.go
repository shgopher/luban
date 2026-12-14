// 原理版：有界负载一致性哈希的在线探测模型。
// 无外部依赖：go run principle.go
// 负载定义为「路由到该节点的请求数」，不是数据条数。
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
)

const (
	nodeCount      = 10
	vnodePerNode   = 50
	requestCount   = 200000
	rankCount      = 100000
	alpha          = 1.1
	defaultEpsilon = 0.25
	traceCount     = 5
)

type point struct {
	hash  uint64
	owner int
}

type hasher struct{}

func (hasher) Sum64(data []byte) uint64 {
	sum := sha256.Sum256(data)
	return binary.LittleEndian.Uint64(sum[:8])
}

func hashString(s string) uint64 { return hasher{}.Sum64([]byte(s)) }

func buildRing(n, v int) []point {
	ring := make([]point, 0, n*v)
	for i := 0; i < n; i++ {
		for j := 0; j < v; j++ {
			name := fmt.Sprintf("%d:node-%02d", j, i)
			ring = append(ring, point{hash: hashString(name), owner: i})
		}
	}
	sort.Slice(ring, func(a, b int) bool { return ring[a].hash < ring[b].hash })
	return ring
}

func firstPoint(ring []point, key string) int {
	h := hashString(key)
	idx := sort.Search(len(ring), func(i int) bool { return ring[i].hash >= h })
	if idx == len(ring) {
		return 0
	}
	return idx
}

// splitmix64：固定种子、固定算法，跨 Go 版本输出一致。
type rng struct{ state uint64 }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) float64() float64 { return float64(r.next()>>11) / float64(1<<53) }

func buildZipf() []float64 {
	cdf := make([]float64, rankCount+1)
	for i := 1; i <= rankCount; i++ {
		cdf[i] = cdf[i-1] + 1/math.Pow(float64(i), alpha)
	}
	return cdf
}

func maxMean(loads []int64, total int64) (float64, float64) {
	var max int64
	for _, v := range loads {
		if v > max {
			max = v
		}
	}
	mean := float64(total) / float64(len(loads))
	return float64(max) / mean, mean
}

func main() {
	epsilon := defaultEpsilon
	if len(os.Args) > 1 {
		if v, err := strconv.ParseFloat(os.Args[1], 64); err == nil && v > 0 && v < 1 {
			epsilon = v
		}
	}
	ring := buildRing(nodeCount, vnodePerNode)
	cdf := buildZipf()
	r := &rng{state: 20261214}
	cap := int64(math.Ceil((1 + epsilon) * float64(requestCount) / float64(nodeCount)))

	plain := make([]int64, nodeCount)
	bounded := make([]int64, nodeCount)
	var spill, probesTotal, rejected int64
	traces := make([]string, 0, traceCount)
	seenRank := make(map[int]bool)

	for i := 0; i < requestCount; i++ {
		u := r.float64() * cdf[rankCount]
		rank := sort.SearchFloat64s(cdf, u)
		if rank > rankCount {
			rank = rankCount
		}
		key := fmt.Sprintf("key:%06d", rank)
		start := firstPoint(ring, key)
		firstOwner := ring[start].owner

		plain[firstOwner]++

		chosen, probes := -1, 0
		prevFirst := bounded[firstOwner]
		for p := 0; p < len(ring); p++ {
			idx := (start + p) % len(ring)
			owner := ring[idx].owner
			probes++
			if bounded[owner] < cap {
				chosen = owner
				break
			}
		}
		if chosen < 0 {
			rejected++
			continue
		}
		bounded[chosen]++
		probesTotal += int64(probes)
		if chosen != firstOwner {
			spill++
		}
		if chosen != firstOwner && len(traces) < traceCount && !seenRank[rank] {
			seenRank[rank] = true
			traces = append(traces, fmt.Sprintf(
				"  %s  首选 node-%02d(已收 %d/%d)  →  实到 node-%02d  探测 %d 跳%s",
				key, firstOwner, prevFirst, cap, chosen, probes,
				map[bool]string{true: "（外溢）", false: ""}[chosen != firstOwner],
			))
		}
	}

	plainMax, mean := maxMean(plain, requestCount)
	boundedMax, _ := maxMean(bounded, requestCount)
	fmt.Printf("节点 %d × 虚节点 %d；请求 %d；Zipf α=%.1f，排名 %d；ε=%.2f，cap=%d/节点\n",
		nodeCount, vnodePerNode, requestCount, alpha, rankCount, epsilon, cap)
	fmt.Println("请求数/节点均值:", int64(mean))
	fmt.Println("策略              最大/均值   外溢请求   平均探测跳数   拒绝")
	fmt.Printf("普通一致性哈希      %.2f       %d          %.2f           %d\n",
		plainMax, 0, 1.0, 0)
	fmt.Printf("有界负载 ε=%.2f     %.2f       %d (%.1f%%)  %.2f           %d\n",
		epsilon, boundedMax, spill, 100*float64(spill)/float64(requestCount),
		float64(probesTotal)/float64(requestCount), rejected)
	fmt.Println("有界策略逐节点请求数:")
	fmt.Println("  ", bounded)
	fmt.Println("前 5 次外溢的手算表（「已收」是落到首选节点前的计数）:")
	for _, t := range traces {
		fmt.Println(t)
	}
}
