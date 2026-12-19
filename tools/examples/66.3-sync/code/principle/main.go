// 原理版：每设备一个游标 + 只拉增量 + 游标只走连续前缀（约 70 行，纯标准库）
// 同一会话 c1 共 5 条消息（seq 1..5）。页里故意带重复、乱序和缺口，观察两台设备的游标怎么走。
package main

import "fmt"

type msg struct {
	seq int
	id  string
}

type device struct {
	name   string
	cursor int
	got    map[int]bool
	seen   map[string]bool
	read   int // 该设备看到的已读位置
}

// apply 收下一整页：先去重，再让游标只推进「从 1 开始一条不断」的连续前缀。
func (d *device) apply(page []msg) (added []int, dropped int) {
	for _, m := range page {
		if d.seen[m.id] {
			dropped++ // 同一个 msg_id 又来一次：丢弃
			continue
		}
		d.seen[m.id] = true
		d.got[m.seq] = true
		added = append(added, m.seq)
	}
	for {
		next := d.cursor + 1
		if !d.got[next] {
			break // 缺口没补上：游标停在这里，绝不跳过
		}
		d.cursor = next
	}
	return added, dropped
}

// markRead 服务端已读位置取 max：更旧的上报直接丢弃（天然幂等）。
func markRead(serverRead *int, reported int) int {
	if reported > *serverRead {
		*serverRead = reported
	}
	return *serverRead
}

func main() {
	m := func(seq int) msg { return msg{seq, fmt.Sprintf("m%03d", seq)} }
	phone := &device{name: "d_phone", got: map[int]bool{}, seen: map[string]bool{}}
	pad := &device{name: "d_pad", got: map[int]bool{}, seen: map[string]bool{}}

	fmt.Println("会话 c1：服务端消息 seq=1..5；推送全丢，只靠拉取")
	fmt.Println("--- d_phone 在线：分 4 页拉取，页内乱序/重复/中途缺一条 ---")
	for i, page := range [][]msg{
		{m(2), m(1), m(2)}, // 乱序到达 + 重复
		{m(4)},             // 第 3 条在传输中丢了：先到的 4 不能推游标
		{m(3), m(4)},       // 补来 3，4 重复一次
		{m(5)},
	} {
		added, dropped := phone.apply(page)
		fmt.Printf("page%d 到达=%v 新增=%v 重复丢弃=%d 连续游标=%d\n", i+1, seqs(page), added, dropped, phone.cursor)
	}

	fmt.Println("--- d_pad 断线后重连：从游标 0 开始分 3 页补拉 ---")
	for i, page := range [][]msg{
		{m(1), m(2)},
		{m(4), m(5)}, // 第 3 条还没到
		{m(3)},
	} {
		added, dropped := pad.apply(page)
		fmt.Printf("page%d 到达=%v 新增=%v 重复丢弃=%d 连续游标=%d\n", i+1, seqs(page), added, dropped, pad.cursor)
	}

	fmt.Println("--- 已读位置：服务端 max 合并 ---")
	serverRead := 0
	fmt.Printf("上报 4 → read_seq=%d\n", markRead(&serverRead, 4))
	fmt.Printf("上报 2（乱序/重试带回的旧值）→ read_seq=%d\n", markRead(&serverRead, 2))

	fmt.Printf("终态: d_phone 游标=%d, d_pad 游标=%d（都收敛到 5）\n", phone.cursor, pad.cursor)
}

func seqs(page []msg) []int {
	out := make([]int, len(page))
	for i, m := range page {
		out[i] = m.seq
	}
	return out
}