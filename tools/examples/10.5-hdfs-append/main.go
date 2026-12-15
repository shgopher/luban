// 原理版：元数据与数据分离 + 追加写的流水线。
// 输入：文件 sales.log，逻辑大小 300MB，块大小 128MB，副本数 3。
// 元数据节点只返回「哪几块、每块按什么顺序写哪三个节点」，数据不经过它。
package main

import "fmt"

type meta struct {
	blocks map[string][]string // 块号 -> 写入流水线上的节点顺序
	files  map[string][]string // 文件名 -> 块号列表
}

// allocate 只改内存里的账本：300MB 切成 3 块（128+128+44），每块 3 个副本。
// 每换一块把首节点轮换一次，避免所有块都从同一个 DataNode 开始写。
func (m *meta) allocate(file string, mb int) []string {
	n := (mb + 127) / 128
	var ids []string
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s-b%02d", file, i)
		nodes := []string{"A", "B", "C"}
		first := i % 3
		nodes = append(nodes[first:], nodes[:first]...)
		m.blocks[id] = nodes
		ids = append(ids, id)
	}
	m.files[file] = ids
	return ids
}

// writeBlock 打印数据流向和 ack 回流；client 是发起写的那一端。
func writeBlock(id string, nodes []string) {
	fmt.Printf("写 %s: client", id)
	for _, n := range nodes {
		fmt.Printf("->%s", n)
	}
	fmt.Print("  ack ")
	for i := len(nodes) - 1; i >= 0; i-- {
		fmt.Printf("%s<-", nodes[i])
	}
	fmt.Println("client")
}

func main() {
	m := &meta{blocks: map[string][]string{}, files: map[string][]string{}}
	for _, id := range m.allocate("sales.log", 300) {
		writeBlock(id, m.blocks[id])
	}
	fmt.Println("账本 files:", m.files)
	fmt.Println("账本 blocks:", m.blocks)
}
