// 原理版：走完存储、调度、map、shuffle、reduce，并统计每步 IO。
package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	raw, _ := os.ReadFile(os.Args[1])
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	dir, _ := os.MkdirTemp("", "luban611-")
	defer os.RemoveAll(dir)
	total, spill, nodes := int64(0), int64(0), []string{"node-a", "node-b"}
	record := func(stage string, n int64) { total += n; fmt.Printf("%-28s %5d 字节\n", stage, n) }
	record("读输入（HDFS 块）", int64(len(raw)))
	var spills, recs []string
	for i := 0; i < len(lines); i += 2 { // 每 2 行切一块，轮流放两节点
		words := strings.Fields(strings.Join(lines[i:min(i+2, len(lines))], " "))
		data := strings.Join(words, "\t1\n") + "\t1\n"
		p := filepath.Join(dir, fmt.Sprintf("map-%d.spill", i/2))
		_ = os.WriteFile(p, []byte(data), 0644)
		spills, spill = append(spills, p), spill+int64(len(data))
		record(fmt.Sprintf("map-%d 写溢写（%s）", i/2, nodes[(i/2)%2]), int64(len(data)))
	}
	for _, p := range spills {
		data, _ := os.ReadFile(p)
		recs = append(recs, strings.Split(strings.TrimSpace(string(data)), "\n")...)
	}
	slices.Sort(recs)
	shuffle := strings.Join(recs, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(dir, "shuffle-0.txt"), []byte(shuffle), 0644)
	record("shuffle 读溢写", spill)
	record("shuffle 写分区（模拟传输）", int64(len(shuffle)))
	record("reduce 读入", int64(len(shuffle)))
	counts := map[string]int{}
	for _, r := range recs {
		var k string
		var n int
		fmt.Sscanf(r, "%s\t%d", &k, &n)
		counts[k] += n
	}
	var out strings.Builder
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(&out, "%s\t%d\n", k, counts[k])
	}
	record("reduce 输出", int64(out.Len()))
	fmt.Printf("总 IO = %d 字节 / 输入 %d 字节 = %.2f×\n", total, len(raw), float64(total)/float64(len(raw)))
	fmt.Print(out.String())
}
