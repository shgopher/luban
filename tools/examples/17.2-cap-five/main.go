package main

import "fmt"

type replica struct {
	name  string
	idx   int
	likes [3]int // 每个副本只改自己那一格，合并时求和
	stock int
	peers int // 能连上的副本数（含自己）
}

func (r *replica) incLikes() string {
	r.likes[r.idx]++
	return fmt.Sprintf("%s 浏览数 +1 → %v（不等别人，回答成功）", r.name, r.likes)
}

func (r *replica) sellCoupon() string {
	if r.peers < 2 { // 库存扣减要多数派：3 个里至少 2 个
		return fmt.Sprintf("%s 库存扣减 → 拒绝（只连上 %d/3）", r.name, r.peers)
	}
	r.stock--
	return fmt.Sprintf("%s 库存扣减 → 成功，剩 %d", r.name, r.stock)
}

func main() {
	a := &replica{name: "A", idx: 0, stock: 100, peers: 2}
	b := &replica{name: "B", idx: 1, stock: 100, peers: 2}
	c := &replica{name: "C", idx: 2, stock: 100, peers: 1}
	fmt.Println("-- 分区：C 被孤立，A/B 互为多数派 --")
	fmt.Println(c.incLikes(), "|", a.incLikes())
	fmt.Println(c.sellCoupon(), "|", a.sellCoupon())
	fmt.Println("-- 恢复：合并 --")
	sum := a.likes[0] + b.likes[1] + c.likes[2]
	fmt.Printf("浏览数 %d+%d+%d=%d，库存以多数派为准=%d\n",
		a.likes[0], b.likes[1], c.likes[2], sum, a.stock)
}
