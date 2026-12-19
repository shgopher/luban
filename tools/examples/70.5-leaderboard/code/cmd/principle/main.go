// 原理版：没有 Redis，用内存里的 slice + 小顶堆维护一个热度榜。
//
// 演示三件事：
//  1. 热度分 = 加权互动 / (小时龄 + 2)^1.5 —— 看手算表，再跑代码对账
//  2. Top-K 小顶堆（O(N log K)）与全量排序（O(N log N)）的结果一致、耗时不同
//  3. 同分时按 id 降序兜底，排名才是确定性的
//
// 运行：go run ./cmd/principle
package main

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"time"
)

type item struct {
	id       string
	likes    int
	comments int
	collects int
	ageHours float64
	score    float64
}

// heat 是榜单的算分规则：互动加权后做时间衰减。
// 权重可以按业务调整；关键是公式公开、只用可重算的输入。
func heat(likes, comments, collects int, ageHours float64) float64 {
	raw := float64(likes) + 3*float64(comments) + 2*float64(collects)
	return raw / math.Pow(ageHours+2, 1.5)
}

// topHeap 是小顶堆：堆顶是当前 Top-K 里最差的那条。
// 分数小的差；同分时 id 小的差（榜单要 id 大的在前）。
type topHeap []item

func (h topHeap) Len() int { return len(h) }
func (h topHeap) Less(i, j int) bool {
	if h[i].score != h[j].score {
		return h[i].score < h[j].score
	}
	return h[i].id < h[j].id
}
func (h topHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *topHeap) Push(x interface{}) { *h = append(*h, x.(item)) }
func (h *topHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// topK 扫一遍就把前 K 名选出来，内存只占 O(K)。
func topK(items []item, k int) []item {
	h := make(topHeap, 0, k)
	for _, it := range items {
		if h.Len() < k {
			heap.Push(&h, it)
			continue
		}
		// 比堆顶（第 K 名）好才替换：分数大，或同分时 id 大。
		worst := h[0]
		if it.score > worst.score || (it.score == worst.score && it.id > worst.id) {
			h[0] = it
			heap.Fix(&h, 0)
		}
	}
	out := []item(h)
	// 堆内顺序不是榜单顺序，按同一比较器排一次，K 很小，代价可忽略。
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].id > out[j].id
	})
	return out
}

// fullSort 对照组：全部排一遍，再取前 K。
func fullSort(items []item, k int) []item {
	cp := append([]item(nil), items...)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].score != cp[j].score {
			return cp[i].score > cp[j].score
		}
		return cp[i].id > cp[j].id
	})
	return cp[:k]
}

func main() {
	// 1. 手算对账：5 条内容，分数保留两位。
	hand := []item{
		{id: "c:000000000001", likes: 100, comments: 10, collects: 20, ageHours: 2},
		{id: "c:000000000002", likes: 200, comments: 0, collects: 0, ageHours: 10},
		{id: "c:000000000003", likes: 50, comments: 20, collects: 10, ageHours: 1},
		{id: "c:000000000004", likes: 80, comments: 5, collects: 5, ageHours: 0.5},
		{id: "c:000000000005", likes: 30, comments: 2, collects: 0, ageHours: 5},
	}
	for i := range hand {
		it := &hand[i]
		it.score = heat(it.likes, it.comments, it.collects, it.ageHours)
	}
	fmt.Println("== 1. 手算对账（Top-3）==")
	fmt.Printf("%-16s %6s %8s %8s %8s %12s\n", "id", "赞", "评论", "收藏", "小时龄", "heat")
	for _, it := range hand {
		fmt.Printf("%-16s %6d %8d %8d %8.1f %12.2f\n", it.id, it.likes, it.comments, it.collects, it.ageHours, it.score)
	}
	fmt.Println("Top-3:")
	for i, it := range topK(hand, 3) {
		fmt.Printf("  #%d %s %.2f\n", i+1, it.id, it.score)
	}

	// 2. 同分兜底：两条分数一样，id 大的排前面。
	fmt.Println("\n== 2. 同分兜底 ==")
	tie := []item{{id: "c:000000000010", score: 10}, {id: "c:000000000009", score: 10}, {id: "c:000000000011", score: 10}}
	for i, it := range topK(tie, 2) {
		fmt.Printf("  #%d %s %.0f\n", i+1, it.id, it.score)
	}

	// 3. 规模对照：10 万条、取前 100，小顶堆 vs 全量排序。
	fmt.Println("\n== 3. 10 万条取 Top-100：小顶堆 vs 全量排序（20 轮）==")
	const n, k = 100000, 100
	items := make([]item, n)
	for i := range items {
		items[i] = item{
			id:       fmt.Sprintf("c:%012d", i+1),
			likes:    (i * 37) % 500,
			comments: (i * 13) % 50,
			collects: (i * 7) % 80,
			ageHours: float64(i % 48),
		}
		items[i].score = heat(items[i].likes, items[i].comments, items[i].collects, items[i].ageHours)
	}
	a := topK(items, k)
	b := fullSort(items, k)
	same := true
	for i := range a {
		if a[i].id != b[i].id {
			same = false
		}
	}
	var tHeap, tSort time.Duration
	for round := 0; round < 20; round++ {
		t0 := time.Now()
		topK(items, k)
		tHeap += time.Since(t0)
		t0 = time.Now()
		fullSort(items, k)
		tSort += time.Since(t0)
	}
	fmt.Printf("结果一致: %v\n", same)
	fmt.Printf("topK 小顶堆 : 20 轮共 %v，平均 %.2f ms\n", tHeap, float64(tHeap.Microseconds())/20/1000)
	fmt.Printf("fullSort 全排: 20 轮共 %v，平均 %.2f ms\n", tSort, float64(tSort.Microseconds())/20/1000)
	fmt.Printf("第 1 名: %s %.2f\n", a[0].id, a[0].score)
}