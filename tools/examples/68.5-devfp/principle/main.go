// 原理版：把每台设备的信号当成一个集合，两两算 Jaccard 相似度；
// 相似度达到阈值就连一条边，最后用并查集把连通的设备归成同一簇。
package main

import "fmt"

// jaccard = 交集大小 ÷ 并集大小：0 表示毫无重合，1 表示完全相同。
func jaccard(a, b map[string]bool) float64 {
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// find 查 x 所在集合的根；顺手把路径上的点直接挂到根上，下一次查得更快。
func find(parent []int, x int) int {
	for parent[x] != x {
		parent[x] = parent[parent[x]]
		x = parent[x]
	}
	return x
}

func main() {
	names := []string{"d1", "d2", "d3", "d4"}
	devices := []map[string]bool{
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "字体:12": true, "Canvas:9f2c": true},
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "字体:12": true, "Canvas:9f2c": true, "UA:131": true},
		{"机型:B08": true, "系统:16.2": true, "时区:UTC+8": true, "字体:20": true, "传感器:7": true},
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "UA:131": true},
	}
	const threshold = 0.60
	parent := []int{0, 1, 2, 3}
	for i := range devices {
		for j := i + 1; j < len(devices); j++ {
			s := jaccard(devices[i], devices[j])
			rel := map[bool]string{true: "连边", false: "不连边"}[s >= threshold]
			if s >= threshold {
				if ri, rj := find(parent, i), find(parent, j); ri != rj {
					parent[ri] = rj
				}
			}
			fmt.Printf("%s vs %s = %.2f %s\n", names[i], names[j], s, rel)
		}
	}
	seen := map[int]bool{}
	cluster := 0
	for i, name := range names {
		if root := find(parent, i); !seen[root] {
			seen[root] = true
			cluster++
			fmt.Printf("簇%d：%s", cluster, name)
			for j := i + 1; j < len(names); j++ {
				if find(parent, j) == root {
					fmt.Printf(" %s", names[j])
				}
			}
			fmt.Println()
		}
	}
}
