package main

import (
	"container/heap"
	"time"
)

// ---------- 存法一：CSR（压缩稀疏行）邻接表 ----------
// offsets[i]..offsets[i+1] 是节点 i 的出边在 to 里的下标区间。
// 比 [][]int 省：省掉每个节点 24 字节的切片头，边全在一段连续内存里，BFS 时 cache 友好。
type graph struct {
	offsets []int32
	to      []int32
}

func buildCSR(v int, from, to []int32) *graph {
	deg := make([]int32, v+1)
	for _, u := range from {
		deg[u+1]++
	}
	for i := 0; i < v; i++ { // 前缀和 → 每个节点的起始下标
		deg[i+1] += deg[i]
	}
	off := make([]int32, v+1)
	copy(off, deg)
	adj := make([]int32, len(to))
	cursor := make([]int32, v)
	copy(cursor, deg[:v])
	for i, u := range from {
		adj[cursor[u]] = to[i]
		cursor[u]++
	}
	return &graph{offsets: off, to: adj}
}

func (g *graph) neighbors(u int32) []int32 { return g.to[g.offsets[u]:g.offsets[u+1]] }

// ---------- Kahn 拓扑排序：每步取入度为 0 的节点 = 贪心 ----------
func kahn(v int, g *graph, indeg []int32) []int32 {
	deg := append([]int32(nil), indeg...)
	queue := make([]int32, 0, v)
	for i := 0; i < v; i++ {
		if deg[i] == 0 {
			queue = append(queue, int32(i)) // 入度 0 =「现在就能做」
		}
	}
	order := make([]int32, 0, v)
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:] // 贪心：谁先变成 0 就先出队
		order = append(order, u)
		for _, w := range g.neighbors(u) {
			deg[w]--
			if deg[w] == 0 {
				queue = append(queue, w)
			}
		}
	}
	return order // 长度 < v 说明有环
}

// ---------- Dijkstra：贪心 + 优先队列 ----------
type item struct {
	node int32
	dist int64
}
type pq []item

func (p pq) Len() int           { return len(p) }
func (p pq) Less(i, j int) bool { return p[i].dist < p[j].dist }
func (p pq) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *pq) Push(x any)        { *p = append(*p, x.(item)) }
func (p *pq) Pop() any          { o := *p; v := o[len(o)-1]; *p = o[:len(o)-1]; return v }

// dijkstra 用带权邻接表 wg[u] = [{v, w}]，权为负时结果无意义（见 main 的反例）
func dijkstra(v int, wg [][]item, src int32) []int64 {
	const inf = int64(1) << 60
	dist := make([]int64, v)
	for i := range dist {
		dist[i] = inf
	}
	dist[src] = 0
	// done 只保证每个节点「只展开一次」，并不阻止它的 dist 被后来的松弛改写：
	// 负权反例里节点 1 的 dist 会从 2 改成 1，但已经按 2 展开出去的节点 3 不会重算。
	done := make([]bool, v)
	h := &pq{{src, 0}}
	for h.Len() > 0 {
		cur := heap.Pop(h).(item)
		if done[cur.node] {
			continue // 堆里的过期副本
		}
		done[cur.node] = true // 出堆后不再展开：负权会让这次展开成为错误来源
		for _, e := range wg[cur.node] {
			if nd := cur.dist + e.dist; nd < dist[e.node] {
				dist[e.node] = nd
				heap.Push(h, item{e.node, nd})
			}
		}
	}
	return dist
}

// bellmanFord：允许负权，O(V·E)，能报出负环
func bellmanFord(v int, edges [][3]int64, src int64) ([]int64, bool) {
	const inf = int64(1) << 60
	dist := make([]int64, v)
	for i := range dist {
		dist[i] = inf
	}
	dist[src] = 0
	neg := false
	for i := 0; i < v; i++ {
		changed := false
		for _, e := range edges {
			u, to, w := e[0], e[1], e[2]
			if dist[u] == inf {
				continue
			}
			if dist[u]+w < dist[to] {
				dist[to] = dist[u] + w
				changed = true
				if i == v-1 {
					neg = true // 第 V 轮还能松弛 → 有负环
				}
			}
		}
		if !changed {
			break
		}
	}
	return dist, neg
}

func bfsTime(g *graph, v int, src int32, reps int) time.Duration {
	best := time.Duration(1<<62 - 1)
	visited := make([]bool, v)
	q := make([]int32, 0, v)
	for r := 0; r < reps; r++ {
		for i := range visited {
			visited[i] = false
		}
		q = q[:0]
		t := time.Now()
		q = append(q, src)
		visited[src] = true
		for len(q) > 0 {
			u := q[0]
			q = q[1:]
			for _, w := range g.neighbors(u) { // 按层扩展：先入先出
				if !visited[w] {
					visited[w] = true
					q = append(q, w)
				}
			}
		}
		if el := time.Since(t); el < best {
			best = el
		}
	}
	return best
}
