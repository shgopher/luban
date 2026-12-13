package main

import (
	"fmt"
	"sort"
)

var services = []string{"order", "payment", "inventory", "pricing", "notify"}
const pNew = 0.10

// 位掩码：第 i 位是 1 表示第 i 个服务是新版本，0 表示旧版本。
func weight(mask int) float64 {
	w := 1.0
	for i := range services {
		if mask>>i&1 == 1 {
			w *= pNew
		} else {
			w *= 1 - pNew
		}
	}
	return w
}

func main() {
	total := 1 << len(services)
	tested := []int{0, 31, 1, 3, 7, 16} // 全旧、全新、order 单新、order+payment、order+payment+inventory、notify 单新
	seen := map[int]bool{}
	for _, m := range tested {
		seen[m] = true
	}
	all, cov := 0.0, 0.0
	for m := 0; m < total; m++ {
		w := weight(m)
		all += w
		if seen[m] {
			cov += w
		}
	}
	fmt.Printf("组合总数 %d；已测 %d（组合覆盖率 %.1f%%）；流量覆盖率 %.1f%%\n",
		total, len(tested), 100*float64(len(tested))/float64(total), 100*cov/all)
	fmt.Printf("手算：全旧 0.9^5=%.5f 单新 0.1*0.9^4=%.5f 双新 0.01*0.9^3=%.5f\n",
		0.9*0.9*0.9*0.9*0.9, 0.1*0.9*0.9*0.9*0.9, 0.01*0.9*0.9*0.9)

	type row struct {
		mask int
		w    float64
	}
	var rows []row
	for m := 0; m < total; m++ {
		if !seen[m] {
			rows = append(rows, row{m, weight(m)})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].w > rows[j].w })
	for i, r := range rows {
		if i == 3 {
			break
		}
		fmt.Printf("补测优先级 %d：mask=%d 权重=%.4f\n", i+1, r.mask, r.w)
	}
}
