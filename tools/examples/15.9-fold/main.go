// 15.9 的配套程序：把 `perf script` 风格的文本栈折叠成火焰图的输入格式。
//
// 真实链路是：
//
//	perf record -F 99 -g -p <pid> -- sleep 30
//	perf script | stackcollapse-perf.pl | flamegraph.pl > out.svg
//
// 这里用一段固定的模拟输出，把“折叠”和“未知符号统计”两件事单独拎出来，
// 方便在没有 perf 的机器上也能跑、能对数字。
package main

import (
	"fmt"
	"sort"
	"strings"
)

// perfScript 模拟 `perf script` 的输出：每个样本 = 一行头 + 若干帧（叶子在前）。
// 真实输出里还有进程名、CPU、时间戳、事件名；折叠器只关心“哪些帧、属于哪个样本”。
const perfScript = `
order 4242 [002] 10:00:01.000: 1000000 cycles:
	ffffffff81000000 main.hotHash
	0000000000401000 main.BenchmarkHash
	0000000000402000 testing.(*B).runN
	0000000000403000 runtime.goexit

order 4242 [003] 10:00:01.010: 1000000 cycles:
	ffffffff81000000 main.hotHash
	0000000000401000 main.BenchmarkHash
	0000000000402000 testing.(*B).runN
	0000000000403000 runtime.goexit

order 4242 [004] 10:00:01.020: 1000000 cycles:
	ffffffff81000000 main.hotHash
	0000000000401000 main.BenchmarkHash
	0000000000402000 testing.(*B).runN
	0000000000403000 runtime.goexit

order 4242 [005] 10:00:01.030: 1000000 cycles:
	ffffffff81000000 runtime.chanrecv1
	0000000000405000 main.BenchmarkBlock
	0000000000402000 testing.(*B).runN

order 4242 [006] 10:00:01.040: 1000000 cycles:
	ffffffff81000000 runtime.chanrecv1
	0000000000405000 main.BenchmarkBlock
	0000000000402000 testing.(*B).runN

order 4242 [007] 10:00:01.050: 1000000 cycles:
	ffffffff81000000 sync.(*Mutex).Unlock
	0000000000406000 main.BenchmarkMutex.func1
	0000000000402000 testing.(*B).runN

order 4242 [008] 10:00:01.060: 1000000 cycles:
	ffffffff81000000 runtime.mallocgc
	0000000000407000 main.allocHot
	0000000000402000 testing.(*B).runN

order 4242 [009] 10:00:01.070: 1000000 cycles:
	ffffffff81000000 runtime.epollwait
	0000000000408000 runtime.netpoll

order 4242 [010] 10:00:01.080: 1000000 cycles:
	0000000000409000 0x409abc
`

type sample struct{ frames []string } // frames[0] 是叶子，最后一个是根

// parse 按空行切样本；以 tab 开头的行是栈帧，其余行是样本头。
func parse(raw string) []sample {
	var out []sample
	var cur sample
	flush := func() {
		if len(cur.frames) > 0 {
			out = append(out, cur)
			cur = sample{}
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, " \r")
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "\t") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			// 帧行形如「地址 符号」；没有符号时最后一列就是地址本身。
			sym := fields[len(fields)-1]
			if strings.HasPrefix(sym, "0x") {
				sym = "[unknown]"
			}
			cur.frames = append(cur.frames, sym)
			continue
		}
		flush() // 新的样本头，先结束上一个样本
	}
	flush()
	return out
}

// fold 把「叶子在前」翻成「根在前」，用分号连接：root;child;leaf。
func fold(s sample) string {
	rootFirst := make([]string, len(s.frames))
	for i, f := range s.frames {
		rootFirst[len(s.frames)-1-i] = f
	}
	return strings.Join(rootFirst, ";")
}

type row struct {
	stack string
	n     int
}

func sorted(counts map[string]int) []row {
	var rows []row
	for k, v := range counts {
		rows = append(rows, row{k, v})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].stack < rows[j].stack
	})
	return rows
}

func main() {
	samples := parse(perfScript)
	counts := map[string]int{}
	self := map[string]int{}
	for _, s := range samples {
		counts[fold(s)]++
		self[s.frames[0]]++ // 叶子 = 真正在 CPU 上执行的那一帧
	}

	fmt.Println("== 折叠后的栈（folded，可直接喂 flamegraph.pl）==")
	for _, r := range sorted(counts) {
		fmt.Printf("%-80s %d\n", r.stack, r.n)
	}

	fmt.Println("\n== self time（叶子函数）==")
	total := len(samples)
	unknown := 0
	for _, l := range sorted(self) {
		fmt.Printf("%-36s %3d  %5.1f%%\n", l.stack, l.n, float64(l.n)/float64(total)*100)
		if l.stack == "[unknown]" {
			unknown += l.n
		}
	}
	fmt.Printf("\n样本 %d；未知符号 %d（%.1f%%）\n", total, unknown, float64(unknown)/float64(total)*100)
	fmt.Printf("采样频率 99Hz × 30s ≈ %d 个样本（这里压缩成 %d 个演示）\n", 99*30, total)
}
