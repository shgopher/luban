// 43.4 分析器：把消费者写下的「分区:位点:毫秒」轨迹读成两张账单。
//
// 停顿时长不是猜的，是从轨迹里算的：同一个分区上，把「被处理的时刻」按时间排好，
// 相邻两次处理之间的空档，就是这段时间里这个分区没人消费——也就是业务看到的中断。
// 重放条数同样是算出来的：同一个「分区:位点」被两个进程各处理了一次，就是重放。
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type hit struct {
	offset int64
	ts     int64
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：go run ./analyze <trace 文件...>")
		os.Exit(2)
	}

	perPart := map[int][]hit{}
	seen := map[string]int{} // "p3:00000123" 出现几次
	for _, path := range os.Args[1:] {
		f, err := os.Open(path)
		if err != nil {
			fmt.Printf("跳过 %s：%v\n", path, err)
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			parts := strings.Split(line, ":")
			if len(parts) != 3 {
				continue
			}
			p, err0 := strconv.Atoi(strings.TrimPrefix(parts[0], "p"))
			o, err1 := strconv.ParseInt(parts[1], 10, 64)
			ts, err2 := strconv.ParseInt(parts[2], 10, 64)
			if err0 != nil || err1 != nil || err2 != nil {
				continue
			}
			perPart[p] = append(perPart[p], hit{o, ts})
			seen[fmt.Sprintf("p%d:%08d", p, o)]++
		}
		f.Close()
	}

	var ps []int
	for p := range perPart {
		ps = append(ps, p)
	}
	sort.Ints(ps)

	fmt.Printf("%-5s %-10s %-7s %-7s %-11s %-10s\n",
		"分区", "位点范围", "条数", "重放", "最长空档", "累计停顿")
	var totalStop, totalDup float64
	for _, p := range ps {
		hs := perPart[p]
		sort.Slice(hs, func(i, j int) bool { return hs[i].ts < hs[j].ts })

		var minO, maxO int64 = hs[0].offset, hs[0].offset
		dup := 0
		for _, h := range hs {
			if h.offset < minO {
				minO = h.offset
			}
			if h.offset > maxO {
				maxO = h.offset
			}
		}
		for k, n := range seen {
			if n > 1 && strings.HasPrefix(k, fmt.Sprintf("p%d:", p)) {
				dup += n - 1
			}
		}

		var maxGap, stopMs int64
		for i := 1; i < len(hs); i++ {
			gap := hs[i].ts - hs[i-1].ts
			if gap > maxGap {
				maxGap = gap
			}
			if gap > 200 { // 200ms 是分辨率下限：正常连续处理只有几毫秒
				stopMs += gap
			}
		}
		fmt.Printf("p%-4d %-10s %-7d %-7d %-11s %-10s\n",
			p, fmt.Sprintf("%d-%d", minO, maxO), len(hs), dup,
			fmt.Sprintf("%dms", maxGap), fmt.Sprintf("%.2fs", float64(stopMs)/1000))
		totalStop += float64(stopMs) / 1000
		totalDup += float64(dup)
	}
	fmt.Printf("\n合计：重放 %.0f 条，停顿 %.2f 分区·秒（只统计 >200ms 的中断）\n", totalDup, totalStop)
}
