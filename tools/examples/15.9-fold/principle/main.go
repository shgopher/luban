package main

import (
	"fmt"
	"slices"
	"strings"
)

func main() {
	raw := "main.hotHash main.BenchmarkHash testing.(*B).runN runtime.goexit|" +
		"main.hotHash main.BenchmarkHash testing.(*B).runN runtime.goexit|" +
		"main.hotHash main.BenchmarkHash testing.(*B).runN runtime.goexit|" +
		"runtime.chanrecv1 main.BenchmarkBlock testing.(*B).runN|" +
		"runtime.chanrecv1 main.BenchmarkBlock testing.(*B).runN|" +
		"sync.(*Mutex).Unlock main.BenchmarkMutex.func1 testing.(*B).runN|" +
		"runtime.mallocgc main.allocHot testing.(*B).runN|" +
		"runtime.epollwait runtime.netpoll|" +
		"0x409abc"
	lines := strings.Split(raw, "|"); counts, unknown := map[string]int{}, 0
	for _, line := range lines {
		f := strings.Fields(line) // 叶子在前
		slices.Reverse(f)         // 翻成根在前
		bad := false
		for i, s := range f {
			if strings.HasPrefix(s, "0x") { // 裸地址：没有符号
				f[i], bad = "[unknown]", true
			}
		}
		counts[strings.Join(f, ";")]++
		if bad { unknown++ }
	}
	keys := make([]string, 0, len(counts))
	for k := range counts { keys = append(keys, k) }
	slices.SortFunc(keys, func(a, b string) int { // 计数降序，平手按栈名
		if counts[a] != counts[b] { return counts[b] - counts[a] }
		return strings.Compare(a, b)
	})
	for _, k := range keys { fmt.Printf("%-80s %d\n", k, counts[k]) }
	fmt.Printf("\n样本 %d；未知符号 %d（%.1f%%）\n", len(lines), unknown, 100*float64(unknown)/float64(len(lines)))
}
