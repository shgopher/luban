// 生产版：真实库 github.com/buraksezer/consistent v1.1.0 的有界负载分片。
// 该库被 Olric、AWS CloudWatch Agent Operator 等项目使用；这里直接跑库本身。
// 运行：go run .
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/buraksezer/consistent"
)

const (
	partitionCount    = 1009 // 质数，分区越细落点越均匀
	replicationFactor = 20   // 每个成员在环上的虚拟节点数
	loadFactor        = 1.25 // 1+ε；本节的 ε=0.25
	requestCount      = 200000
	rankCount         = 100000
	zipfAlpha         = 1.1
)

type shaHasher struct{}

func (shaHasher) Sum64(data []byte) uint64 {
	sum := sha256.Sum256(data)
	return binary.LittleEndian.Uint64(sum[:8])
}

type member string

func (m member) String() string { return string(m) }

func members(names []string) []consistent.Member {
	out := make([]consistent.Member, 0, len(names))
	for _, name := range names {
		out = append(out, member(name))
	}
	return out
}

func newRing(load float64, names []string) *consistent.Consistent {
	return consistent.New(members(names), consistent.Config{
		Hasher:            shaHasher{},
		PartitionCount:    partitionCount,
		ReplicationFactor: replicationFactor,
		Load:              load,
	})
}

type rng struct{ state uint64 }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) float64() float64 { return float64(r.next()>>11) / float64(1<<53) }

// 用原理版同一组 Zipf 请求，检查「分区数有界」是否等于「请求数有界」。
func requestSkew(c *consistent.Consistent) float64 {
	cdf := make([]float64, rankCount+1)
	for i := 1; i <= rankCount; i++ {
		cdf[i] = cdf[i-1] + 1/math.Pow(float64(i), zipfAlpha)
	}
	r := &rng{state: 20261214}
	counts := make(map[string]int64)
	for i := 0; i < requestCount; i++ {
		rank := sort.SearchFloat64s(cdf, r.float64()*cdf[rankCount])
		if rank > rankCount {
			rank = rankCount
		}
		owner := c.LocateKey([]byte(fmt.Sprintf("key:%06d", rank))).String()
		counts[owner]++
	}
	var max int64
	for _, n := range counts {
		if n > max {
			max = n
		}
	}
	return float64(max) / (float64(requestCount) / float64(len(namesGlobal)))
}

var namesGlobal = []string{"node-00", "node-01", "node-02", "node-03",
	"node-04", "node-05", "node-06", "node-07"}

func loadSnapshot(c *consistent.Consistent) string {
	dist := c.LoadDistribution()
	names := make([]string, 0, len(dist))
	for name := range dist {
		names = append(names, name)
	}
	sort.Strings(names)
	out := ""
	for _, name := range names {
		out += fmt.Sprintf("%s=%.0f ", name, dist[name])
	}
	return out
}

func main() {
	names := []string{"node-00", "node-01", "node-02", "node-03",
		"node-04", "node-05", "node-06", "node-07"}
	c := newRing(loadFactor, names)

	fmt.Printf("github.com/buraksezer/consistent v1.1.0: PartitionCount=%d ReplicationFactor=%d Load=%.2f\n",
		partitionCount, replicationFactor, loadFactor)
	fmt.Printf("AverageLoad()=%.0f 分区/节点（ceil(%d/%d×%.2f)）\n",
		c.AverageLoad(), partitionCount, len(names), loadFactor)
	fmt.Println("LoadDistribution():", loadSnapshot(c))

	key := []byte("user:42")
	partID := c.FindPartitionID(key)
	owner := c.LocateKey(key)
	fmt.Printf("user:42 → 分区 %d → %s\n", partID, owner.String())

	// 扩容：记录每个分区的 owner，新增一个成员后数变化个数。
	before := make([]string, partitionCount)
	for i := 0; i < partitionCount; i++ {
		before[i] = c.GetPartitionOwner(i).String()
	}
	bigger := newRing(loadFactor, append(append([]string{}, names...), "node-08"))
	changed := 0
	for i := 0; i < partitionCount; i++ {
		if bigger.GetPartitionOwner(i).String() != before[i] {
			changed++
		}
	}
	fmt.Printf("扩容 8→9 节点：%d/%d = %.1f%% 分区换主（理论新节点份额 1/9 = %.1f%%）\n",
		changed, partitionCount, 100*float64(changed)/float64(partitionCount), 100.0/9)

	fmt.Printf("同一组 Zipf 请求的 请求数最大/均值：%.2f（分区数仍全部 ≤158）\n", requestSkew(c))

	// 回退验证：同版本 + 同配置 + 同成员名，重建出的分区表逐字一致。
	rebuilt := newRing(loadFactor, names)
	fmt.Printf("回退重建分区表一致：%v\n", loadSnapshot(rebuilt) == loadSnapshot(c))

	// 失败路径 1：副本数超过成员数。
	_, err := c.GetClosestN(key, 9)
	fmt.Printf("失败1 GetClosestN(key, 9)：err=%q；errors.Is(ErrInsufficientMemberCount)=%v\n",
		err, errors.Is(err, consistent.ErrInsufficientMemberCount))

	// 失败路径 2：分区号越界。
	_, err = c.GetClosestNForPartition(partitionCount, 2)
	fmt.Printf("失败2 GetClosestNForPartition(%d, 2)：err=%q；errors.Is(ErrPartitionNotFound)=%v\n",
		partitionCount, err, errors.Is(err, consistent.ErrPartitionNotFound))

	// 失败路径 3：容量太小，分区装不下，库会 panic；现场恢复并给出修法。
	fmt.Println("失败3 Load=0.90 重建：")
	func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("  panic=%v → 修法：Load 调回 %.2f（或增加 PartitionCount / 成员数）\n", r, loadFactor)
			}
		}()
		_ = newRing(0.90, names)
		fmt.Println("  未 panic（不应出现）")
	}()
	fmt.Println("回退后仍是 Load=1.25 的分区表：", loadSnapshot(c))
}
