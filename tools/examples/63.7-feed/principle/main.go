// 63.7 原理版：不装组件，7 个用户看清 推 / 拉 / 推拉结合 的代价差别。跑法：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"slices"
)

type post struct {
	id, ts int
	who    string
}

// 作者 → 粉丝。A 有 3 个粉（普通用户）；V 有 4 个粉，达到阈值算大 V。
var fans = map[string][]string{"A": {"B", "C", "D"}, "V": {"D", "E", "F", "G"}}

// pull：这位作者的帖子是否留到读时再拉（pull=全拉，mix=只有大 V 拉，push=全推）
func pull(mode, who string) bool { return mode == "pull" || (mode == "mix" && len(fans[who]) >= 4) }

func main() {
	posts := []post{{101, 1, "A"}, {201, 2, "V"}, {102, 3, "A"}, {202, 4, "V"}}
	for _, mode := range []string{"push", "pull", "mix"} {
		inbox, rows := map[string][]int{}, 0
		for _, p := range posts { // 发布：写进每个粉丝的收件箱
			if !pull(mode, p.who) {
				for _, f := range fans[p.who] {
					inbox[f] = append(inbox[f], p.id)
					rows++
				}
			}
		}
		feed := []int{}
		for i := len(posts) - 1; i >= 0; i-- { // 读 D：倒着扫 posts（已按时间升序）
			p := posts[i]
			if slices.Contains(inbox["D"], p.id) || (slices.Contains(fans[p.who], "D") && pull(mode, p.who)) {
				feed = append(feed, p.id)
			}
		}
		fmt.Printf("%-4s 写收件箱 %2d 行 | D 的信息流=%v\n", mode, rows, feed)
	}
}
