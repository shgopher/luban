// 原理版：一次提交改了哪些包，沿反向依赖边要重测哪些包。
// 纯标准库、固定种子，三端输出逐字一致。
package main

import (
	"fmt"
	"math/rand"
	"sort"
)

const (
	nPkg    = 120 // 10 个平台包（svc000-svc009）+ 110 个服务包
	nPlat   = 10
	nCommit = 400
)

func main() {
	r := rand.New(rand.NewSource(42))
	rev := make([][]int, nPkg) // 反向边：被依赖包 → 依赖它的包
	for i := 1; i < nPlat; i++ {
		rev[i-1] = append(rev[i-1], i) // 平台包串成链
	}
	for i := nPlat; i < nPkg; i++ {
		for k := 0; k < 1+r.Intn(2); k++ {
			d := r.Intn(nPlat)
			rev[d] = append(rev[d], i)
		}
		if i > nPlat && r.Intn(10) < 3 {
			d := nPlat + r.Intn(i-nPlat)
			rev[d] = append(rev[d], i)
		}
	}

	var direct, closure []int
	for c := 0; c < nCommit; c++ {
		seen := map[int]bool{}
		for k := 0; k < 1+r.Intn(3); k++ { // 一次提交改 1-3 个包
			seen[r.Intn(nPkg)] = true
		}
		direct = append(direct, len(seen))
		q := make([]int, 0, len(seen))
		for p := range seen {
			q = append(q, p)
		}
		for len(q) > 0 {
			p := q[0]
			q = q[1:]
			for _, up := range rev[p] {
				if !seen[up] {
					seen[up] = true
					q = append(q, up)
				}
			}
		}
		closure = append(closure, len(seen))
	}

	pick := func(xs []int, q float64) int {
		s := append([]int(nil), xs...)
		sort.Ints(s)
		return s[int(float64(len(s)-1)*q)]
	}
	const per, fixed = 20.0, 60.0 // 每包测试 20 秒 + 固定开销 60 秒
	all := float64(nPkg)*per + fixed
	median, p90 := float64(pick(closure, .5))*per+fixed, float64(pick(closure, .9))*per+fixed
	fmt.Printf("仓库: %d 包（%d 平台包 + %d 服务）· 提交: %d 次\n", nPkg, nPlat, nPkg-nPlat, nCommit)
	fmt.Printf("直接改动: p50=%d p90=%d max=%d\n", pick(direct, .5), pick(direct, .9), pick(direct, 1))
	sum := 0
	for _, c := range closure {
		sum += c
	}
	fmt.Printf("受影响闭包: p50=%d p90=%d p99=%d max=%d 均值=%.2f\n",
		pick(closure, .5), pick(closure, .9), pick(closure, .99), pick(closure, 1), float64(sum)/float64(nCommit))
	fmt.Printf("全量: %.0f 秒 (%.1f 分钟)\n", all, all/60)
	fmt.Printf("只测受影响(中位): %.0f 秒 (%.1f 分钟) → 省 %.0f%%\n", median, median/60, (1-median/all)*100)
	fmt.Printf("只测受影响(p90):  %.0f 秒 (%.1f 分钟) → 省 %.0f%%\n", p90, p90/60, (1-p90/all)*100)
	fmt.Printf("平台包 svc000 闭包=%d 包 · 服务包 svc119 闭包=%d 包\n", closureOf(rev, 0), closureOf(rev, nPkg-1))
}

func closureOf(rev [][]int, start int) int {
	seen := map[int]bool{start: true}
	q := []int{start}
	for len(q) > 0 {
		p := q[0]
		q = q[1:]
		for _, up := range rev[p] {
			if !seen[up] {
				seen[up] = true
				q = append(q, up)
			}
		}
	}
	return len(seen)
}
