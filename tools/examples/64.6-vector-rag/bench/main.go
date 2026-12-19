// 基准：5000 条 32 维向量、50 个簇、top-10，量 nprobe 换 recall 与扫描量。
// 输出固定（随机种子固定），不同机器、不同 Go 版本结果一致。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const (
	nVec   = 5000
	nQuery = 100
	dim    = 32
	nList  = 50
	topK   = 10
)

type vec []float64

func dist(a, b vec) float64 {
	var s float64
	for i := range a {
		d := a[i] - b[i]
		s += d * d
	}
	return math.Sqrt(s)
}

func topKIDs(q vec, data []vec, ids []int, k int) []int {
	type pair struct {
		id int
		d  float64
	}
	ps := make([]pair, len(ids))
	for i, id := range ids {
		ps[i] = pair{id, dist(q, data[id])}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].d < ps[j].d })
	out := make([]int, 0, k)
	for i := 0; i < k && i < len(ps); i++ {
		out = append(out, ps[i].id)
	}
	return out
}

func main() {
	r := rand.New(rand.NewSource(7))
	centers := make([]vec, nList)
	for i := range centers {
		centers[i] = make(vec, dim)
		for d := 0; d < dim; d++ {
			centers[i][d] = r.NormFloat64()
		}
	}
	data := make([]vec, nVec)
	lists := make([][]int, nList)
	for i := 0; i < nVec; i++ {
		c := centers[r.Intn(nList)]
		v := make(vec, dim)
		for d := 0; d < dim; d++ {
			v[d] = c[d] + r.NormFloat64()*1.4
		}
		data[i] = v
		best, bestD := 0, math.Inf(1)
		for j, c := range centers {
			if dd := dist(v, c); dd < bestD {
				best, bestD = j, dd
			}
		}
		lists[best] = append(lists[best], i)
	}

	all := make([]int, nVec)
	for i := range all {
		all[i] = i
	}
	queries := make([]vec, nQuery)
	for i := range queries {
		c := centers[r.Intn(nList)]
		q := make(vec, dim)
		for d := 0; d < dim; d++ {
			q[d] = c[d] + r.NormFloat64()*1.4
		}
		queries[i] = q
	}

	fmt.Println("=== IVF 基准：5000 条 32 维向量、50 个簇、top-10 ===")
	fmt.Println("nprobe  平均扫描向量  recall@10")
	for _, nprobe := range []int{1, 5, 10, 20, 50} {
		hits, scanned := 0, 0
		for _, q := range queries {
			type cp struct {
				id int
				d  float64
			}
			cs := make([]cp, nList)
			for j, c := range centers {
				cs[j] = cp{j, dist(q, c)}
			}
			sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
			var cand []int
			for k := 0; k < nprobe; k++ {
				cand = append(cand, lists[cs[k].id]...)
				scanned += len(lists[cs[k].id])
			}
			got := topKIDs(q, data, cand, topK)
			truth := topKIDs(q, data, all, topK)
			set := map[int]bool{}
			for _, id := range got {
				set[id] = true
			}
			for _, id := range truth {
				if set[id] {
					hits++
				}
			}
		}
		fmt.Printf("%-8d %-14d %.3f\n", nprobe, scanned/nQuery,
			float64(hits)/float64(nQuery*topK))
	}
	fmt.Printf("暴力      %-14d 1.000\n", nVec)
}
