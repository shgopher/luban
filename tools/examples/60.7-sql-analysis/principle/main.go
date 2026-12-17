// 原理版：5 笔订单，把支持度、置信度和 Apriori 剪枝算一遍。
// 运行：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"strings"
)

// 每笔订单是一个 set：用逗号分隔，重复商品只写一次。
var orders = []string{"牛奶,面包", "牛奶,面包", "牛奶,面包,啤酒", "牛奶,啤酒", "啤酒"}

func support(items ...string) float64 {
	hit := 0
	for _, o := range orders {
		ok := true
		for _, it := range items {
			if !strings.Contains(","+o+",", ","+it+",") {
				ok = false
			}
		}
		if ok {
			hit++
		}
	}
	return float64(hit) / float64(len(orders))
}

func main() {
	const min = 0.40
	n := len(orders)
	fmt.Printf("订单数=%d, min_support=%.2f\n", n, min)
	freq := []string{}
	for _, a := range []string{"牛奶", "面包", "啤酒"} {
		s := support(a)
		fmt.Printf("support(%s) = %d/%d = %.2f\n", a, int(s*float64(n)+0.5), n, s)
		if s >= min {
			freq = append(freq, a)
		}
	}
	fmt.Println("频繁 1 项集:", freq)
	for i := 0; i < len(freq); i++ {
		for j := i + 1; j < len(freq); j++ {
			a, b := freq[i], freq[j]
			s := support(a, b)
			tag := "剪掉"
			if s >= min {
				tag = "保留"
			}
			fmt.Printf("support(%s,%s) = %d/%d = %.2f  %s\n", a, b, int(s*float64(n)+0.5), n, s, tag)
		}
	}
	fmt.Println("3 项候选: 0 个（面包,啤酒 0.20 被剪，含它的超集不再生成）")
	for _, r := range [][2]string{{"牛奶", "啤酒"}, {"啤酒", "牛奶"}} {
		a, b := r[0], r[1]
		fmt.Printf("confidence(%s→%s) = %.2f/%.2f = %.2f\n", a, b, support(a, b), support(a), support(a, b)/support(a))
	}
}
