// 原理版：不依赖 Redis / MySQL，用内存里的 map + 切片演示 Feed 的
// 推、拉、推拉结合，以及「读路径过滤 + (score,id) 双游标翻页」。
//
// 场景：dave 关注了两个人——普通作者 alice（粉丝 1）和大 V bob（粉丝 2，阈值 bigV=2）。
// 运行：go run ./cmd/principle
package main

import (
	"fmt"
	"sort"
)

type post struct {
	id    string
	auth  string
	score int64 // 发布时冻结的毫秒时间戳
}

const bigV = 2 // 粉丝数达到这个阈值就改成「拉」；真实系统是 50 万，这里压到 2 方便手算

func main() {
	fans := map[string]int{"alice": 1, "bob": 2}
	outbox := map[string][]post{ // 发件箱：每个作者发过的全部内容
		"alice": {{"c1", "alice", 100}, {"c2", "alice", 95}},
		"bob":   {{"c3", "bob", 98}, {"c4", "bob", 96}},
	}
	inbox := map[string][]post{} // dave 的收件箱：只收「推」过来的内容
	for _, p := range append(append([]post{}, outbox["alice"]...), outbox["bob"]...) {
		if fans[p.auth] < bigV { // 普通作者：发布时推给每个粉丝
			inbox["dave"] = append(inbox["dave"], p)
		}
	}
	fmt.Println("推完后的收件箱:", ids(inbox["dave"]))

	followed := []string{"alice", "bob"}
	blocked := map[string]bool{}

	cand := merge(inbox["dave"], pull(followed, outbox, fans), blocked)
	fmt.Println("读到的候选:", ids(cand))
	p1, cur := page(cand, nil, 2)
	fmt.Printf("第 1 页: %s 游标=(%d,%s)\n", ids(p1), cur.score, cur.id)

	outbox["bob"] = append(outbox["bob"], post{"c5", "bob", 110}) // 翻页中 bob 发新内容：大 V 不推
	cand = merge(inbox["dave"], pull(followed, outbox, fans), blocked)
	p2, _ := page(cand, cur, 2)
	fmt.Printf("第 2 页: %s（c5 在游标之上，刷新才出现）\n", ids(p2))

	blocked["alice"] = true
	cand = merge(inbox["dave"], pull(followed, outbox, fans), blocked)
	fmt.Println("拉黑 alice 后:", ids(cand))
}

// pull：只去「大 V」的发件箱里取；普通作者的内容已经在收件箱里了，不再重复拉。
func pull(followed []string, outbox map[string][]post, fans map[string]int) []post {
	var out []post
	for _, u := range followed {
		if fans[u] >= bigV {
			out = append(out, outbox[u]...)
		}
	}
	return out
}

// merge：收件箱 + 拉来的发件箱，过滤拉黑作者，按 (score, id) 降序排成一条时间线。
func merge(inbox, pulled []post, blocked map[string]bool) []post {
	seen := map[string]bool{}
	var out []post
	for _, p := range append(append([]post{}, inbox...), pulled...) {
		if blocked[p.auth] || seen[p.id] {
			continue
		}
		seen[p.id] = true
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].id > out[j].id
	})
	return out
}

// page：游标 cur 是上一页最后一条的 (score, id)；下一页只要「严格小于游标」的内容。
func page(all []post, cur *post, n int) ([]post, *post) {
	var out []post
	for _, p := range all {
		if cur != nil && !less(p, *cur) {
			continue
		}
		out = append(out, p)
		if len(out) == n {
			break
		}
	}
	if len(out) == 0 {
		return out, cur
	}
	last := out[len(out)-1]
	return out, &last
}

func less(a, b post) bool { // a 排在 b 后面（更旧）
	if a.score != b.score {
		return a.score < b.score
	}
	return a.id < b.id
}

func ids(ps []post) string {
	s := "["
	for i, p := range ps {
		if i > 0 {
			s += " "
		}
		s += p.id
	}
	return s + "]"
}