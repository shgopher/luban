// 41.11 原理版最小实现：一个假集群 + 一个「两种重定向都认」的客户端，40 行左右。
// 跑法： go run ./principle/minimal
package main

import "fmt"

// crc16：Redis 算槽用的校验函数（CRC16-XMODEM，多项式 0x1021、初值 0）。
func crc16(s string) int {
	x := 0
	for i := 0; i < len(s); i++ {
		x ^= int(s[i]) << 8
		for b := 0; b < 8; b++ {
			if x&0x8000 != 0 {
				x = (x<<1) ^ 0x1021
			} else {
				x <<= 1
			}
			x &= 0xffff
		}
	}
	return x
}

type node struct {
	name      string
	data      map[string]string // 这台机器上实际存着的 key
	ownerOf   map[int]string    // 全量槽表：槽号 → 属主名字
	migrating int               // 正在迁出的槽号，-1 表示没有
	importing bool              // 是否正在导入这个槽
}

// 处理一次请求：命中返回值；否则给 MOVED（永久）或 ASK（临时）。
func (n *node) get(key string, asking bool) (val, moved, ask string) {
	s := crc16(key) % 16384
	if n.ownerOf[s] != n.name { // 槽不归我
		if n.importing && asking {
			return n.data[key], "", "" // 带了 ASKING：这次放行
		}
		return "", n.ownerOf[s], "" // 否则告诉他真属主
	}
	if v, ok := n.data[key]; ok {
		return v, "", ""
	}
	if n.migrating == s {
		return "", "", "B" // 槽在迁出、这个 key 已搬走 → 临时改道
	}
	return "(nil)", "", ""
}

func main() {
	ownerOf := map[int]string{}
	for s := 0; s < 16384; s++ {
		if s <= 10922 {
			ownerOf[s] = "A"
		} else {
			ownerOf[s] = "C"
		}
	}
	a := &node{name: "A", data: map[string]string{}, ownerOf: ownerOf, migrating: -1}
	b := &node{name: "B", data: map[string]string{"foo": "v1"}, ownerOf: ownerOf, migrating: -1, importing: true}
	c := &node{name: "C", data: map[string]string{}, ownerOf: ownerOf, migrating: crc16("foo") % 16384}
	nodes := map[string]*node{"A": a, "B": b, "C": c}

	cur, asking := "A", false // 起始故意连 A（不属主）；asking 是连接级标记
	for hops := 1; hops <= 8; hops++ {
		val, moved, ask := nodes[cur].get("foo", asking)
		if val != "" {
			fmt.Printf("值=%q，共 %d 次请求\n", val, hops)
			return
		}
		if moved != "" { // 永久搬迁：更新缓存，清标记
			cur, asking = moved, false
			continue
		}
		cur, asking = ask, true // 临时改道：下一跳先发 ASKING
	}
	fmt.Println("打转 8 跳仍未取到")
}
