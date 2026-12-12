package main

// 44.4 原理版：把四种列式编码的手算过程写成可跑的 Go，不依赖任何数据库。
// 输入固定：12 行 city / status / ts；输出字节数与正文手算表逐项对齐。

import (
	"fmt"
	"time"
)

func main() {
	// 1) 字典编码 + 位打包：3 个不同城市，id 只需 2 位。
	cities := []string{"北京", "上海", "广州", "北京", "上海", "广州",
		"北京", "上海", "广州", "北京", "上海", "广州"}
	dict := map[string]int{}
	ids := make([]int, 0, len(cities))
	rawCity, dictBytes := 0, 0
	for _, c := range cities {
		rawCity += len(c) // UTF-8：一个汉字 3 字节
		if _, ok := dict[c]; !ok {
			dict[c] = len(dict)
			dictBytes += len(c) // 每个不同值只存一次
		}
		ids = append(ids, dict[c])
	}
	packed := (len(ids)*2 + 7) / 8 // 3 个不同值 → 每个 id 2 位，12*2=24 位=3 字节
	fmt.Printf("city   原始=%dB  字典=%dB+%d个id=%dB(%.1fx)  位打包=%dB+%dB=%dB(%.1fx)\n",
		rawCity, dictBytes, len(ids), dictBytes+len(ids), float64(rawCity)/float64(dictBytes+len(ids)),
		dictBytes, packed, dictBytes+packed, float64(rawCity)/float64(dictBytes+packed))

	// 2) RLE：相同的连续值只存 (id, 连续次数)，4 段就是 4 对。
	status := []int{0, 0, 0, 1, 1, 2, 2, 2, 2, 0, 0, 0}
	name := []string{"paid", "pending", "refunded"} // 4 + 7 + 8 = 19 B
	rawStatus, statusDict := 0, 0
	for _, n := range name {
		statusDict += len(n)
	}
	for _, s := range status {
		rawStatus += len(name[s])
	}
	runs := 1
	for i := 1; i < len(status); i++ {
		if status[i] != status[i-1] {
			runs++
		}
	}
	rleBytes := runs * 2 // 每个 (id, count) 各 1 字节
	fmt.Printf("status 原始=%dB  字典=%dB+12个id=%dB(%.1fx)  RLE=%dB+%d对*2B=%dB(%.1fx)\n",
		rawStatus, statusDict, len(status), float64(rawStatus)/float64(statusDict+len(status)),
		statusDict, runs, statusDict+rleBytes, float64(rawStatus)/float64(statusDict+rleBytes))

	// 3) Delta：时间戳有序时只存基准值 + 相邻差值。
	layout := "2006-01-02T15:04:05Z"
	base := "2026-12-13T00:00:00Z"
	prev, _ := time.Parse(layout, base)
	deltaBytes := len(base)
	for i := 1; i < 12; i++ {
		cur, _ := time.Parse(layout, fmt.Sprintf("2026-12-13T00:00:%02dZ", i))
		d := int(cur.Sub(prev).Seconds())
		if d > 255 || d < 0 {
			panic("差值超过 1 字节，手算口径失效")
		}
		deltaBytes++ // 本例 d 恒为 1，1 字节够存
		prev = cur
	}
	fmt.Printf("ts     原始=%dB  Delta=%dB基准+11个差值*1B=%dB(%.1fx)\n",
		len(base)*12, len(base), deltaBytes, float64(len(base)*12)/float64(deltaBytes))
}
