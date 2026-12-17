// Package benchdemo 用来演示 go test -bench 的基准测试入口。
package benchdemo

import "strings"

// JoinSlow 是拼接订单号的朴素写法：字符串是不可变的，每次 += 都要复制一遍。
func JoinSlow(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

// JoinFast 用 strings.Builder 一次分块写入，只在最后转成字符串。
func JoinFast(ids []string) string {
	var b strings.Builder
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(id)
	}
	return b.String()
}
