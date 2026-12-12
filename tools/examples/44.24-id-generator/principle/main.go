// 原理版：Snowflake 的位分配、反解、时钟回拨与低 QPS 热点。
// 不依赖任何中间件，注入固定的毫秒时间戳，go run . 即可复现同一组数字。
package main

import "fmt"

const (
	epoch            int64 = 1_600_000_000_000 // 自定义纪元：2020-09-13 起算
	nodeBits, seqBits uint  = 10, 12
	node             int64 = 1
	maxSeq           int64 = (1 << 12) - 1
)

type snow struct {
	last, seq int64
	back      int
}

// ts 是相对自定义纪元的毫秒数。
func packSeq(ts, seq int64) int64 {
	return (ts << (nodeBits + seqBits)) | (node << seqBits) | seq
}

func unpack(id int64) (ts, n, seq int64) {
	seq = id & maxSeq
	n = (id >> seqBits) & ((1 << nodeBits) - 1)
	ts = (id >> (nodeBits + seqBits)) + epoch
	return
}

// guard=true 时回拨复用 last 继续加序列；false 时把序列清零（天真实现）。
func (s *snow) next(now int64, guard bool) int64 {
	ts := now - epoch
	if ts < s.last {
		s.back++
		if guard {
			ts = s.last
		} else {
			s.seq = 0
		}
	}
	if ts == s.last {
		s.seq++
	} else {
		s.seq = 0
	}
	if s.seq > maxSeq {
		panic("sequence exhausted: 4096 ids in one millisecond")
	}
	s.last = ts
	return packSeq(ts, s.seq)
}

func main() {
	t := int64(1_700_000_000_000)

	naive := &snow{}
	a := naive.next(t, false)
	b := naive.next(t+1, false)
	c := naive.next(t, false)
	fmt.Printf("天真实现  a=%d  b=%d  c=%d  a==c=%v\n", a, b, c, a == c)

	safe := &snow{}
	a2 := safe.next(t, true)
	b2 := safe.next(t+1, true)
	c2 := safe.next(t, true)
	ts, n, seq := unpack(c2)
	fmt.Printf("防护实现  a=%d  b=%d  c=%d  a==c=%v  回拨=%d 次\n", a2, b2, c2, a2 == c2, safe.back)
	fmt.Printf("c 反解  时间戳=%d  机器位=%d  序列=%d\n", ts, n, seq)

	low := &snow{}
	shards := [4]int{}
	for i := 0; i < 1000; i++ {
		id := low.next(t+int64(i), true)
		shards[id%4]++
	}
	fmt.Printf("低 QPS 每毫秒一个，1000 个 ID 按 id%%4 分片：%v\n", shards)
	fmt.Printf("位容量  单节点=%d/ms  节点数=%d  纪元跨度≈%.1f 年\n",
		maxSeq+1, int64(1)<<nodeBits, float64(int64(1)<<41)/1000/86400/365)
}
