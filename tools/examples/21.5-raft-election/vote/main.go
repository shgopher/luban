package main

import "fmt"

// upToDate 复刻 Raft RequestVote 的「日志至少一样新」比较：
// 先比最后一条日志的任期，任期相同才比长度（索引）。
func upToDate(candTerm, candIndex, voterTerm, voterIndex int) bool {
	if candTerm != voterTerm {
		return candTerm > voterTerm
	}
	return candIndex >= voterIndex
}

func main() {
	fmt.Printf("例1 候选(3,3) vs 投票人(2,2)：赞成=%v\n", upToDate(3, 3, 2, 2))
	fmt.Printf("例2 候选(2,3) vs 投票人(3,2)：赞成=%v\n", upToDate(2, 3, 3, 2))
	fmt.Printf("例3 候选(2,2) vs 投票人(2,2)：赞成=%v\n", upToDate(2, 2, 2, 2))
}
