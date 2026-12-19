// 63.7 实测：2000 路发件箱做 k 路归并、取全局最新的 20 条，单次要多久。
// 跑法：GO111MODULE=off go run main.go
package main

import (
	"container/heap"
	"fmt"
	"math/rand"
	"sort"
	"time"
)

type item struct{ val, list int }

type pq []item

func (p pq) Len() int           { return len(p) }
func (p pq) Less(i, j int) bool { return p[i].val > p[j].val } // 大顶堆：最新（最大）的在前
func (p pq) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *pq) Push(x any)        { *p = append(*p, x.(item)) }
func (p *pq) Pop() any {
	old := *p
	x := old[len(old)-1]
	*p = old[:len(old)-1]
	return x
}

func main() {
	r := rand.New(rand.NewSource(7))
	const follows, perBox, top, rounds = 2000, 10, 20, 2000

	// 2000 个发件箱，每个 10 条 feed_id，按时间倒序（越大越新）
	boxes := make([][]int, follows)
	for i := range boxes {
		boxes[i] = make([]int, perBox)
		for j := range boxes[i] {
			boxes[i][j] = r.Intn(1_000_000_000)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(boxes[i])))
	}

	// mergeTop：每路先取第 0 条（最新）进堆，弹出最大的一条后再从该路补下一条
	mergeTop := func() []int {
		h := make(pq, follows)
		for i := range boxes {
			h[i] = item{boxes[i][0], i}
		}
		heap.Init(&h)
		idx := make([]int, follows)
		out := make([]int, 0, top)
		for len(out) < top {
			x := heap.Pop(&h).(item)
			out = append(out, x.val)
			idx[x.list]++
			if idx[x.list] < perBox {
				heap.Push(&h, item{boxes[x.list][idx[x.list]], x.list})
			}
		}
		return out
	}

	t0 := time.Now()
	for i := 0; i < rounds; i++ {
		mergeTop()
	}
	el := time.Since(t0)
	one := float64(el.Microseconds()) / rounds
	fmt.Printf("%d 路归并取前 %d: 单次 %.0f µs, 单核 %.1fk 次/秒\n", follows, top, one, 1e6/one/1e3)
	fmt.Printf("前 5 条: %v\n", mergeTop()[:5])
}