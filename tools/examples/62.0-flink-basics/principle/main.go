// 原理版：把 Flink 的「状态 + 位点一起存档」用 Go 手写一遍。
// 只有一个算子、只有一个进程，没有 barrier 对齐（那是 62.3 的内容）。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
)

// snapshot 就是 checkpoint 的内容：位点 + 算子状态，打成一个 JSON 存到磁盘。
type snapshot struct {
	Offset int            `json:"offset"` // 已经处理到第几条（恢复时从这里往后读）
	Counts map[string]int `json:"counts"` // 每个词的累计次数，相当于 Flink 的 KeyedState
}

func main() {
	snapPath := flag.String("snapshot", "snapshot.json", "快照文件路径")
	every := flag.Int("every", 5, "每处理几条打一次快照")
	crashAt := flag.Int("crash-at", 0, "处理到第几条时模拟进程猝死（0 表示不崩）")
	resume := flag.Bool("resume", false, "启动时若快照存在，就从快照续算")
	noCheckpoint := flag.Bool("no-checkpoint", false, "完全不打快照，用来对照")
	flag.Parse()

	input := flag.Arg(0)
	data, err := os.ReadFile(input)
	if err != nil {
		fmt.Println("读输入失败:", err)
		os.Exit(1)
	}
	var records []string
	for _, line := range splitLines(string(data)) {
		records = append(records, line)
	}

	// 状态：没有 checkpoint 时，这两样东西只活在内存里，进程一死就归零。
	offset := 0
	counts := map[string]int{}
	if *resume {
		if s, err := loadSnapshot(*snapPath); err == nil {
			offset, counts = s.Offset, s.Counts
			fmt.Printf("RESTORE offset=%d %s\n", offset, formatCounts(counts))
		} else {
			fmt.Println("没有快照可恢复，从 0 开始:", err)
		}
	}

	processed := 0 // 这一次进程里读了多少条，用来算「崩溃后一共处理了几遍」
	for offset < len(records) {
		counts[records[offset]]++ // 状态更新：这个词的次数 +1
		offset++
		processed++

		if *crashAt > 0 && offset == *crashAt {
			fmt.Printf("CRASH offset=%d processed=%d（模拟被 kill -9：内存里的状态全没了）\n", offset, processed)
			os.Exit(3)
		}
		if !*noCheckpoint && offset%*every == 0 {
			if err := saveSnapshot(*snapPath, snapshot{Offset: offset, Counts: counts}); err != nil {
				fmt.Println("写快照失败:", err)
				os.Exit(4)
			}
			fmt.Printf("CHECKPOINT offset=%d %s\n", offset, formatCounts(counts))
		}
	}

	fmt.Printf("RESULT %s total=%d processed=%d\n", formatCounts(counts), sum(counts), processed)
}

// saveSnapshot 先写临时文件再改名：改名是原子操作，避免快照写到一半断电，
// 留下一个「看起来存在、其实半截」的文件——Flink 也是先写临时文件再提交。
func saveSnapshot(path string, s snapshot) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadSnapshot(path string) (snapshot, error) {
	var s snapshot
	b, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}

func formatCounts(c map[string]int) string {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += " "
		}
		out += fmt.Sprintf("%s:%d", k, c[k])
	}
	return out
}

func sum(c map[string]int) int {
	n := 0
	for _, v := range c {
		n += v
	}
	return n
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
