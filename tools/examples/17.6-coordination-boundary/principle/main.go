package main

import (
	"fmt"
	"sort"
)

func main() {
	aUsers := []string{"u1", "u2", "u3"}
	bUsers := []string{"u3", "u4"}
	aAmount, bAmount := 300, 200
	opening, aDraw, bDraw := 100, 60, 60

	fmt.Printf("分区 A：用户 %v，金额 %d，取款 %d\n", aUsers, aAmount, aDraw)
	fmt.Printf("分区 B：用户 %v，金额 %d，取款 %d\n", bUsers, bAmount, bDraw)
	// ① 只增金额：多来一笔只会让和变大，所以两边相加就是全局值。
	fmt.Printf("\n① 金额：%d + %d = %d，直接相加就是全局值\n", aAmount, bAmount, aAmount+bAmount)

	// ② 两个分区都含 u3；分别计数再相加会把它算两遍。
	set := map[string]struct{}{}
	for _, u := range aUsers {
		set[u] = struct{}{}
	}
	for _, u := range bUsers {
		set[u] = struct{}{}
	}
	keys := make([]string, 0, len(set))
	for u := range set {
		keys = append(keys, u)
	}
	sort.Strings(keys) // map 遍历顺序不稳定，排序后才能与正文对账
	fmt.Printf("② 人数：|A|+|B|=%d，集合并=%d %v，多算 %d\n",
		len(aUsers)+len(bUsers), len(set), keys, len(aUsers)+len(bUsers)-len(set))

	// ③ 两边都判「100-60 >= 0」通过，合起来却越过底线。
	fmt.Printf("③ 取款：A 判 %d-%d=%d>=0，B 判 %d-%d=%d>=0\n",
		opening, aDraw, opening-aDraw, opening, bDraw, opening-bDraw)
	fmt.Printf("   合并：%d-%d-%d=%d < 0，不变式「余额 >= 0」被破坏\n",
		opening, aDraw, bDraw, opening-aDraw-bDraw)
}
