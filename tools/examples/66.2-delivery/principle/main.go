// 66.2 原理版：40 行 Go 跑通「上行幂等 + 连续前缀游标」，只靠标准库，不依赖 Redis / MySQL。
// go run main.go
package main

import "fmt"

type stored struct {
	msgID string
	seq   int
}

func main() {
	// 服务端内存里的“消息表 + 去重表 + 会话 seq 计数器”
	var table []stored
	dedupe := map[string]string{} // client_msg_id -> msg_id
	seq := 0

	send := func(clientMsgID string) (string, int) {
		if id, ok := dedupe[clientMsgID]; ok { // 重发：命中幂等键，返回第一条，不消耗 seq
			for _, m := range table {
				if m.msgID == id {
					return m.msgID, m.seq
				}
			}
		}
		seq++
		id := fmt.Sprintf("m-%d", seq)
		dedupe[clientMsgID] = id
		table = append(table, stored{id, seq})
		return id, seq
	}

	id1, s1 := send("cmid-1") // 第 1 次发送
	id2, s2 := send("cmid-1") // 同一 client_msg_id 重发
	id3, s3 := send("cmid-2") // 另一条新消息
	fmt.Printf("first=%s/%d resend=%s/%d next=%s/%d seq=%d rows=%d\n",
		id1, s1, id2, s2, id3, s3, seq, len(table))

	// 收端：按到达顺序 2、1、3 记下，游标只沿「连续前缀」推进
	got := map[int]bool{}
	cursor := 0
	for _, arrived := range []int{2, 1, 3} {
		got[arrived] = true
		for got[cursor+1] {
			cursor++
		}
		fmt.Printf("收到 seq=%d 后 cursor=%d\n", arrived, cursor)
	}
}