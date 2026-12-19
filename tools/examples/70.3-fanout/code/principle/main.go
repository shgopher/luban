// 70.3 原理版：一次发布把关注边扩散成收件箱——seq 快照 + keyset 分页 + 整页重试 + 幂等写入。
// 只用 Go 标准库：go run ./principle
package main

import "fmt"

type rel struct{ follower, seq int64 } // seq：关注发生的全局创建序，越大越新

func main() {
	rels := []rel{{1, 1}, {2, 2}, {3, 3}, {4, 4}, {5, 5}} // 发布瞬间拍快照
	snapshot, cursor := int64(5), int64(0)
	const pageSize = 2
	inbox := map[int64]map[string]bool{} // 粉丝 -> 收件箱帖子集合（ZSET 的等价物）

	for pageNo := 1; ; pageNo++ {
		var page []rel // keyset：只取 seq > cursor 且 seq <= snapshot 的一页
		for _, r := range rels {
			if r.seq > cursor && r.seq <= snapshot && len(page) < pageSize {
				page = append(page, r)
			}
		}
		if len(page) == 0 {
			break
		}
		if pageNo == 2 { // 翻到第 2 页时粉丝 6 关注了作者：seq=6，超快照
			rels = append(rels, rel{6, 6})
		}
		for attempt := 1; attempt <= 2; attempt++ {
			if pageNo == 2 && attempt == 1 {
				fmt.Println("第 2 页第 1 次写失败，整页重试")
				continue
			}
			for _, r := range page {
				if inbox[r.follower] == nil {
					inbox[r.follower] = map[string]bool{}
				}
				inbox[r.follower]["feed:9001"] = true // 同一 member 再写不新增：幂等
			}
			break
		}
		fmt.Printf("页 %d：cursor=%d 写入粉丝 ", pageNo, cursor)
		for _, r := range page {
			fmt.Printf("%d ", r.follower)
		}
		fmt.Println()
		cursor = page[len(page)-1].seq
	}
	for f := int64(1); f <= 6; f++ {
		fmt.Printf("粉丝 %d 收件箱帖子数=%d\n", f, len(inbox[f]))
	}
}
