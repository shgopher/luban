// 四种布局，同一批订单：数一数每个查询要碰多少个元素。
// 运行：go run code/principle.go
package main

import (
	"fmt"
	"strings"
)

type order struct{ id, user, item string }

func main() {
	rows := []order{
		{"o1", "u1", "i1"}, {"o2", "u1", "i2"},
		{"o3", "u2", "i1"}, {"o4", "u2", "i3"},
		{"o5", "u3", "i2"}, {"o6", "u3", "i3"},
	}

	// KV：key 是订单号，value 是一整条订单；value 里面有什么，KV 不关心。
	kv := map[string]string{}
	for _, o := range rows {
		kv[o.id] = o.user + "|" + o.item
	}
	v, ok := kv["o4"]
	fmt.Printf("A 按订单号 o4 取一笔：KV 碰 1 个 key，命中=%v，值=%s\n", ok, v)

	// 文档：一个用户一个文档，订单直接嵌在文档里。
	docs := map[string][]string{
		"u1": {"i1", "i2"}, "u2": {"i1", "i3"}, "u3": {"i2", "i3"},
	}
	n := 0
	for range kv {
		n++ // 没有“按 user 查”的入口，只能把 key 全过一遍
	}
	fmt.Printf("B 取 u1 最近 2 单：KV 全扫 %d 个 key；文档读 1 个文档（%d 件）；", n, len(docs["u1"]))

	// 列族：row key = 用户号 + 倒序时间 + 订单号，同一用户的数据挨着放。
	cf := map[string]string{
		"u1#2#o2": "i2", "u1#1#o1": "i1",
		"u2#4#o4": "i3", "u2#3#o3": "i1",
		"u3#6#o6": "i3", "u3#5#o5": "i2",
	}
	rowsTouched := 0
	for k := range cf {
		if strings.HasPrefix(k, "u1#") {
			rowsTouched++
		}
	}
	fmt.Printf("列族按前缀扫 %d 行（不用看其他人的数据）\n", rowsTouched)

	// 图：顶点是用户和商品，边是“买过”；跳一步就是沿边走。
	graph := map[string][]string{
		"i1": {"u1", "u2"}, "i2": {"u1", "u3"}, "i3": {"u2", "u3"},
		"u1": {"i1", "i2"}, "u2": {"i1", "i3"}, "u3": {"i2", "i3"},
	}
	seen := map[string]bool{"i1": true}
	frontier := []string{"i1"}
	visited := 0
	for range 2 {
		next := []string{}
		for _, from := range frontier {
			for _, to := range graph[from] {
				if !seen[to] {
					seen[to] = true
					visited++
					next = append(next, to)
				}
			}
		}
		frontier = next
	}
	fmt.Printf("C 从商品 i1 走两跳：图访问 %d 个新顶点；另外三种布局都要全扫后在应用层自己拼\n", visited)
}
