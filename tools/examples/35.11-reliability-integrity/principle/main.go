// 最小演示：双副本 + 每块校验和 + scrub 巡检，演示静默损坏怎么被发现并修复。
// 这是 6 块数据的教学模型，不是存储引擎；真实 sqlite3 + 校验清单在 ../production。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import (
	"fmt"
	"hash/crc32"
)

type block struct {
	data string
	sum  uint32
}

func makeBlock(data string) block {
	return block{data: data, sum: crc32.ChecksumIEEE([]byte(data))}
}

func (b block) valid() bool {
	return crc32.ChecksumIEEE([]byte(b.data)) == b.sum
}

// scrub 逐块校验副本；发现坏块就返回行号，供上层从另一个副本修复。
func scrub(blocks []block) []int {
	var bad []int
	for i, b := range blocks {
		if !b.valid() {
			bad = append(bad, i)
		}
	}
	return bad
}

func main() {
	rows := []string{"order:1001:99.00", "order:1002:12.50", "order:1003:8.00",
		"order:1004:45.00", "order:1005:3.20", "order:1006:77.70"}
	replicaA := make([]block, len(rows))
	replicaB := make([]block, len(rows))
	for i, r := range rows {
		replicaA[i] = makeBlock(r)
		replicaB[i] = makeBlock(r)
	}

	// 模拟静默损坏：第 3 块（下标 2）一个字符被改成 X，校验和没有跟着改。
	bad := []byte(replicaA[2].data)
	bad[0] = 'X'
	replicaA[2].data = string(bad)

	fmt.Println("① 损坏后直接读：副本 A 返回的是坏数据，调用方看不出来")
	fmt.Printf("  副本A[2].data = %q（校验和记录的是 %08x，实际算出 %08x）\n",
		replicaA[2].data, replicaA[2].sum, crc32.ChecksumIEEE([]byte(replicaA[2].data)))

	fmt.Println("② scrub 巡检逐块校验")
	fmt.Printf("  副本A 坏块下标：%v\n", scrub(replicaA))
	fmt.Printf("  副本B 坏块下标：%v\n", scrub(replicaB))

	fmt.Println("③ 用副本 B 修复副本 A 的坏块")
	for _, i := range scrub(replicaA) {
		replicaA[i] = replicaB[i]
		fmt.Printf("  已修复 [%d]：%q\n", i, replicaA[i].data)
	}
	fmt.Printf("  修复后副本A 坏块下标：%v\n", scrub(replicaA))
}
