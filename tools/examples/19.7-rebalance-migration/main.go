// 19.7 原理版：一次可回滚的分区迁移，状态机走完 copy → catchup → switch → rollback。
// 输入钉死：旧节点 10 行 (id 1..10)，拷贝期间 4 条写 (2 条更新 + 2 条新增 id 11/12)。
package main

import "fmt"

type shard struct{ rows map[int]int } // id -> 版本号，版本号只用来看更新是否追上

func (s *shard) put(id, ver int) { s.rows[id] = ver }

func main() {
	old := &shard{rows: map[int]int{}}
	for id := 1; id <= 10; id++ {
		old.put(id, 0)
	}
	moved := &shard{rows: map[int]int{}}

	// ① 全量拷贝：按主键升序扫，记下断点 lastKey
	lastKey := 0
	for id := 1; id <= 10; id++ {
		moved.put(id, old.rows[id])
		lastKey = id
	}
	fmt.Printf("copy     lastKey=%d old=%d moved=%d backlog=0 owner=old\n", lastKey, len(old.rows), len(moved.rows))

	// ② 拷贝期间写入落到旧节点，同时进增量日志（id, version）
	writes := [][2]int{{2, 1}, {11, 0}, {12, 0}, {3, 1}}
	for _, w := range writes {
		old.put(w[0], w[1])
	}
	fmt.Printf("writes   old=%d moved=%d backlog=%d owner=old\n", len(old.rows), len(moved.rows), len(writes))

	// ③ 追平：回放日志，直到 backlog=0 才允许切路由
	for _, w := range writes {
		moved.put(w[0], w[1])
	}
	fmt.Printf("catchup  old=%d moved=%d backlog=0 owner=old v2=%d\n", len(old.rows), len(moved.rows), moved.rows[2])

	// ④ 切换：owner 改指向新节点；窗口内双写，两边都保持最新
	owner := "new"
	old.put(13, 0)
	moved.put(13, 0)
	old.put(2, 2)
	moved.put(2, 2)
	fmt.Printf("switch   old=%d moved=%d backlog=0 owner=%s\n", len(old.rows), len(moved.rows), owner)

	// ⑤ 回滚：owner 指回旧节点；旧节点因双写仍是最新，不丢写
	owner = "old"
	fmt.Printf("rollback old=%d moved=%d owner=%s v2=%d\n", len(old.rows), len(moved.rows), owner, old.rows[2])

	// ⑥ 追不平：每轮写 5 条、只回放 2 条，积压逐轮变大
	backlog := 0
	for round := 1; round <= 4; round++ {
		backlog += 5 - 2
		fmt.Printf("lag%d=%d ", round, backlog)
	}
	fmt.Println()
}
