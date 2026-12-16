// 原理版：把审计事件串成哈希链，改一条 / 删一条都能当场发现。
// 纯 Go 标准库，GO111MODULE=off go run main.go 即可跑。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Event 是一条审计事件：谁、何时、对什么、做了什么、结果，再加链指针与自身哈希。
type Event struct {
	Seq    int
	Time   string
	Actor  string
	Action string
	Target string
	Result string
	Prev   string
	Hash   string
}

const genesis = "0000000000000000" // 链的第一格：固定的全 0，不是任何事件的哈希

// digest 把一条事件的七个字段拼成一行，压成 64 位十六进制摘要。
// 输入变一个字节，输出就完全不同——这是「改一条就断链」的根。
func digest(e Event) string {
	line := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s", e.Seq, e.Time, e.Actor, e.Action, e.Target, e.Result, e.Prev)
	sum := sha256.Sum256([]byte(line))
	return hex.EncodeToString(sum[:])
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// build 从上一条的 Hash 取下一条的 Prev，逐条串起来。
func build(rows []Event) []Event {
	prev := genesis
	for i := range rows {
		rows[i].Prev = prev
		rows[i].Hash = digest(rows[i])
		prev = rows[i].Hash
	}
	return rows
}

// verify 从头到尾走两件事：Prev 是否等于上一条的 Hash；本条 Hash 是否还算得出同样的值。
func verify(rows []Event) string {
	prev := genesis
	for _, e := range rows {
		if e.Prev != prev {
			return fmt.Sprintf("BROKEN: seq %d prev=%s want=%s", e.Seq, short(e.Prev), short(prev))
		}
		if digest(e) != e.Hash {
			return fmt.Sprintf("BROKEN: seq %d hash mismatch", e.Seq)
		}
		prev = e.Hash
	}
	return fmt.Sprintf("OK: %d events chained", len(rows))
}

func main() {
	// 同一组输入会在生产版复用：4 条事件，时间固定为构造值，便于手算对齐。
	rows := []Event{
		{1, "2026-12-10T09:00:00Z", "alice", "login", "web-console", "success", "", ""},
		{2, "2026-12-10T09:05:00Z", "bob", "export", "user-table:100000", "success", "", ""},
		{3, "2026-12-10T09:07:00Z", "carol", "delete", "order:42", "denied", "", ""},
		{4, "2026-12-10T09:11:00Z", "dave", "grant", "role:admin", "success", "", ""},
	}
	chain := build(rows)

	fmt.Println("== chain (first 8 hex) ==")
	for _, e := range chain {
		fmt.Printf("seq=%d actor=%-5s action=%-6s result=%-7s prev=%s hash=%s\n",
			e.Seq, e.Actor, e.Action, e.Result, short(e.Prev), short(e.Hash))
	}
	fmt.Println("verify(good):", verify(chain))

	tampered := make([]Event, len(chain))
	copy(tampered, chain)
	tampered[1].Result = "denied" // 有人把「导出成功」改成「拒绝」，哈希却还是旧的
	fmt.Println("verify(tampered seq=2):", verify(tampered))

	dropped := append([]Event{}, chain[:2]...)
	dropped = append(dropped, chain[3:]...) // 直接删掉 seq=3
	fmt.Println("verify(dropped seq=3):", verify(dropped))
}
