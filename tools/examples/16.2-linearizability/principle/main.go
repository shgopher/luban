package main

import (
	"fmt"
	"os"
	"text/tabwriter"
)

// op 是一条历史记录：proc 进程号，write 是否为写，val 值，start/end 调用与返回时刻。
type op struct {
	proc       int
	write      bool
	val        int
	start, end int
}

type history struct {
	name string
	ops  []op
}

// 五段历史的时间刻度是整数，便于手算；读的 val 是它实际返回的值。
var histories = []history{
	{"H1 写完成后读到新值", []op{{0, true, 1, 0, 1}, {1, false, 1, 2, 3}}},
	{"H2 写完成后读到旧值", []op{{0, true, 1, 0, 1}, {1, false, 0, 2, 3}}},
	{"H3 同进程先读 1 再读 0", []op{{0, true, 1, 0, 1}, {1, false, 1, 2, 3}, {1, false, 0, 4, 5}}},
	{"H4 两进程看到相反的写序", []op{
		{0, true, 1, 0, 1}, {0, true, 2, 2, 3},
		{1, false, 1, 4, 5}, {1, false, 2, 6, 7},
		{2, false, 2, 4, 5}, {2, false, 1, 6, 7},
	}},
	{"H5 并发写后两个读各见一个", []op{
		{0, true, 1, 0, 5}, {1, true, 2, 1, 6},
		{2, false, 1, 7, 8}, {3, false, 2, 7, 8},
	}},
}

// sequentialLegal 按 p 的顺序重放：寄存器初值 0，写改值，读必须等于当前值。
func sequentialLegal(p []int, h history) bool {
	reg := 0
	for _, i := range p {
		o := h.ops[i]
		if o.write {
			reg = o.val
		} else if reg != o.val {
			return false
		}
	}
	return true
}

// dfs 逐位构造全序。rt=true 时额外要求「先返回的操作排在前」与「同进程先调用排在前」。
func dfs(k int, p []int, used []bool, h history, rt bool) bool {
	if k == len(p) {
		return sequentialLegal(p, h)
	}
	for i := range h.ops {
		if used[i] {
			continue
		}
		legal := true
		if rt { // 实时顺序：候选 i 若在某个已排操作 j 调用之前就返回，i 不能排在 j 后面
			for _, j := range p[:k] {
				if h.ops[i].end <= h.ops[j].start {
					legal = false
					break
				}
			}
		}
		for j := range h.ops { // 程序顺序：同进程更早调用的操作必须先排
			if !used[j] && h.ops[j].proc == h.ops[i].proc && h.ops[j].start < h.ops[i].start {
				legal = false
				break
			}
		}
		if !legal {
			continue
		}
		p[k] = i
		used[i] = true
		if dfs(k+1, p, used, h, rt) {
			return true
		}
		used[i] = false
	}
	return false
}

func exists(h history, rt bool) bool {
	return dfs(0, make([]int, len(h.ops)), make([]bool, len(h.ops)), h, rt)
}

type link struct {
	name string
	ms   float64
}

var links = []link{
	{"同城 0.5ms", 0.5},
	{"同城跨区 2ms", 2},
	{"北京–上海 30ms", 30},
	{"中美 180ms", 180},
}

func main() {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "历史\t线性一致\t顺序一致")
	for _, h := range histories {
		fmt.Fprintf(w, "%s\t%v\t%v\n", h.name, exists(h, true), exists(h, false))
	}
	w.Flush()

	fmt.Fprintln(w, "链路\tRTT(ms)\t串行上限(op/s)\t1000 路流水线上限(op/s)")
	for _, l := range links {
		serial := 1000 / l.ms // 1 秒除以一次往返的毫秒数
		fmt.Fprintf(w, "%s\t%g\t%.0f\t%.0f\n", l.name, l.ms, serial, serial*1000)
	}
	w.Flush()
}
