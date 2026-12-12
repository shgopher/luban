// 原理版：把「分库分表」的路由、基因法、扩容迁移量用 Go 独立演示。
// 不连任何数据库，go run principle.go 即可跑；输入固定，输出可与正文手算对账。
package main

import (
	"fmt"
	"sort"
)

type order struct {
	id       int // 订单号；基因法低位带分片信息
	userID   int
	merchant int
	amount   int
}

func main() {
	const n = 8 // 8 个分片
	shards := make([][]order, n)

	// 写入 1000 个用户 × 每人 10 单 = 10000 单。
	// 分片键 user_id；订单号用基因法编入 user_id%n，使按订单号、按用户都落在同一片。
	seq := 0
	for uid := 1; uid <= 1000; uid++ {
		for j := 0; j < 10; j++ {
			seq++
			id := seq*n + uid%n
			shards[id%n] = append(shards[id%n], order{id: id, userID: uid, merchant: uid%3 + 1, amount: (seq*37)%1000 + 1})
		}
	}
	fmt.Print("分片行数：")
	for _, rows := range shards {
		fmt.Printf(" %d", len(rows))
	}
	fmt.Println()

	// 路由①：按订单号查（基因法保证 id%n == userID%n）
	sample := shards[2][0]
	hit := shards[sample.id%n]
	fmt.Printf("① 订单号 %d → 分片 %d，命中用户 %d（其余 7 片不访问）\n", sample.id, sample.id%n, hit[0].userID)

	// 路由②：按 user_id 查
	uid := sample.userID
	fmt.Printf("② 用户 %d → 分片 %d，共 %d 单\n", uid, uid%n, countUser(shards[uid%n], uid))

	// 跨分片：按 merchant 查 + 深分页 offset/limit
	m, offset, limit := 2, 200, 10
	page, scanned := queryOffset(shards, m, offset, limit)
	fmt.Printf("③ 商家 %d offset=%d：扫 %d 行，返回 %d 行，首行金额 %d\n", m, offset, scanned, len(page), page[0].amount)
	cursorPage, scannedCursor := queryCursor(shards, m, 1<<30, limit)
	fmt.Printf("   游标版：扫 %d 行，返回 %d 行，首行 id %d（省 %.0f 倍）\n",
		scannedCursor, len(cursorPage), cursorPage[0].id, float64(scanned)/float64(scannedCursor))

	// 扩容 8→16：取模有多少行要搬
	moved := 0
	for _, rows := range shards {
		for _, o := range rows {
			if o.id%n != o.id%(2*n) {
				moved++
			}
		}
	}
	fmt.Printf("④ 扩容 8→16：搬 %d/%d 行（%.0f%%）\n", moved, seq, 100*float64(moved)/float64(seq))
}

func countUser(rows []order, uid int) int {
	c := 0
	for _, o := range rows {
		if o.userID == uid {
			c++
		}
	}
	return c
}

// queryOffset 广播 + 内存归并：每片取 offset+limit 条。
func queryOffset(shards [][]order, merchant, offset, limit int) (page []order, scanned int) {
	var cand []order
	for _, rows := range shards {
		var picked []order
		for _, o := range rows {
			if o.merchant == merchant {
				picked = append(picked, o)
			}
		}
		sort.Slice(picked, func(i, j int) bool { return picked[i].amount > picked[j].amount })
		if len(picked) > offset+limit {
			picked = picked[:offset+limit]
		}
		scanned += len(picked)
		cand = append(cand, picked...)
	}
	sort.Slice(cand, func(i, j int) bool { return cand[i].amount > cand[j].amount })
	if len(cand) > offset {
		cand = cand[offset:]
	}
	if len(cand) > limit {
		cand = cand[:limit]
	}
	return cand, scanned
}

// queryCursor 游标分页：每片只取 limit 条。
func queryCursor(shards [][]order, merchant, cursor, limit int) (page []order, scanned int) {
	var cand []order
	for _, rows := range shards {
		var picked []order
		for _, o := range rows {
			if o.merchant == merchant && o.id < cursor {
				picked = append(picked, o)
			}
		}
		sort.Slice(picked, func(i, j int) bool { return picked[i].id > picked[j].id })
		if len(picked) > limit {
			picked = picked[:limit]
		}
		scanned += len(picked)
		cand = append(cand, picked...)
	}
	sort.Slice(cand, func(i, j int) bool { return cand[i].id > cand[j].id })
	if len(cand) > limit {
		cand = cand[:limit]
	}
	return cand, scanned
}
