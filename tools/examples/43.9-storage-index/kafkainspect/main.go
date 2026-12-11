// 43.9 生产版工具：直接读真实 Kafka 段目录里的 .log / .index，把稀疏索引摊开
//
// 跑法：go run ./kafkainspect -dir /path/to/<topic>-<n>
//
// 做三件事：
//  1. 按文件名（baseOffset）把段排好，列出每段的日志字节数、索引字节数
//  2. 把 .index 的 8 字节项逐条解出来（4 字节相对 offset + 4 字节物理位置，大端）
//  3. 自检：offset 与位置必须都单调递增，且位置落在日志文件范围内
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type entry struct {
	relOffset uint32
	position  uint32
}

func main() {
	dir := flag.String("dir", "", "Kafka 分区目录，例如 /tmp/kafka-logs/idx-lab-0")
	show := flag.Int("show", 3, "每段打印前几项")
	flag.Parse()
	if *dir == "" {
		fmt.Println("用法：go run ./kafkainspect -dir <分区目录>")
		os.Exit(2)
	}

	names, err := filepath.Glob(filepath.Join(*dir, "*.log"))
	if err != nil || len(names) == 0 {
		fmt.Printf("没找到 .log 文件：%v\n", err)
		os.Exit(1)
	}
	sort.Slice(names, func(i, j int) bool { return baseOffsetOf(names[i]) < baseOffsetOf(names[j]) })

	for _, logPath := range names {
		base := baseOffsetOf(logPath)
		idxPath := strings.TrimSuffix(logPath, ".log") + ".index"

		logSize := fileSize(logPath)
		idxStat := fileSize(idxPath)
		entries, raw := readIndex(idxPath)

		fmt.Printf("段 %s  baseOffset=%d\n", filepath.Base(strings.TrimSuffix(logPath, ".log")), base)
		if len(entries) == 0 {
			fmt.Printf("  .log %d B · .index %d B · 索引项 0（空段，还没写过）\n\n", logSize, idxStat)
			continue
		}
		fmt.Printf("  .log %d B · .index 落盘 %d B（含预分配）· 有效 %d B（%d 项）\n",
			logSize, idxStat, raw, len(entries))
		if logSize > 0 {
			fmt.Printf("  每项平均覆盖 %.0f B 日志（log.index.interval.bytes 的实测值）\n",
				float64(logSize)/float64(len(entries)))
		}
		fmt.Printf("  索引/日志 = 1/%.0f\n", float64(logSize)/float64(raw))

		// 前几项：offset 与位置各是什么
		fmt.Print("  前几项（相对 offset → 物理位置）:")
		n := *show
		if n > len(entries) {
			n = len(entries)
		}
		for _, e := range entries[:n] {
			fmt.Printf(" %d→%d", e.relOffset, e.position)
		}
		fmt.Println()

		// 自检：单调 + 位置在文件内
		bad := 0
		for i := 1; i < len(entries); i++ {
			if entries[i].relOffset <= entries[i-1].relOffset {
				bad++
			}
			if entries[i].position <= entries[i-1].position {
				bad++
			}
		}
		for _, e := range entries {
			if int64(e.position) > logSize {
				bad++
			}
		}
		if bad == 0 {
			fmt.Printf("  自检：offset 与位置单调递增，位置全部落在 %d B 之内 ✓\n\n", logSize)
		} else {
			fmt.Printf("  自检：发现 %d 处异常 ✗\n\n", bad)
		}
	}
}

// readIndex 逐条解 8 字节项；遇到 (0,0) 视为预分配区起点，停下
func readIndex(path string) ([]entry, int) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0
	}
	var out []entry
	for i := 0; i+8 <= len(b); i += 8 {
		rel := binary.BigEndian.Uint32(b[i : i+4])
		pos := binary.BigEndian.Uint32(b[i+4 : i+8])
		if rel == 0 && pos == 0 {
			break
		}
		out = append(out, entry{rel, pos})
	}
	return out, len(out) * 8
}

func baseOffsetOf(logPath string) int64 {
	name := strings.TrimSuffix(filepath.Base(logPath), ".log")
	v, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}
