// 43.9 生产版工具：把 RocketMQ 的 CommitLog 和 ConsumeQueue 摊开
//
// 两种模式：
//   go run ./rocketmqinspect -mode commitlog -file <CommitLog> -n 12
//       顺序解出前 n 条记录：物理位置、总长、队列、队列内偏移、主题、消息体
//   go run ./rocketmqinspect -mode cq -cq <ConsumeQueue 文件> -commitlog <CommitLog> -n 6
//       按 20 字节一项解 ConsumeQueue，再拿每项的物理偏移跳到 CommitLog 读本体，
//       验证“第 N 条的位置 = N×20”和“两次绝对定位”
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
)

const cqEntrySize = 20 // 8 字节物理偏移 + 4 字节消息长度 + 8 字节 tag hash

func main() {
	mode := flag.String("mode", "commitlog", "commitlog | cq")
	file := flag.String("file", "", "CommitLog 文件路径（commitlog 模式）")
	cq := flag.String("cq", "", "ConsumeQueue 文件路径（cq 模式）")
	cqBase := flag.Int64("cqbase", 0, "ConsumeQueue 文件的起始队列偏移（取文件名里的数字）")
	n := flag.Int("n", 8, "打印多少条")
	flag.Parse()

	switch *mode {
	case "commitlog":
		dumpCommitLog(*file, *n)
	case "cq":
		dumpConsumeQueue(*cq, *file, *cqBase, *n)
	default:
		fmt.Println("mode 只能是 commitlog 或 cq")
	}
}

// dumpCommitLog 从文件头顺序读记录，按 RocketMQ 固定 88 字节头解字段
func dumpCommitLog(path string, n int) {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Println("读不到文件：", err)
		return
	}
	fmt.Printf("%-10s %-8s %-5s %-6s %-6s %-8s %-10s %s\n",
		"物理位置", "总长", "队列", "队列位点", "体长", "时间戳", "主题", "消息体前 24 字节")
	pos := int64(0)
	for i := 0; i < n && pos+88 <= int64(len(b)); i++ {
		total := int32(binary.BigEndian.Uint32(b[pos:]))
		if total <= 0 {
			break
		}
		queueID := int32(binary.BigEndian.Uint32(b[pos+12:]))
		queueOffset := int64(binary.BigEndian.Uint64(b[pos+20:]))
		storeTS := int64(binary.BigEndian.Uint64(b[pos+56:]))
		bodyLen := int32(binary.BigEndian.Uint32(b[pos+84:]))
		body := b[pos+88 : pos+88+int64(bodyLen)]
		topicLen := int(b[pos+88+int64(bodyLen)])
		topic := string(b[pos+88+int64(bodyLen)+1 : pos+88+int64(bodyLen)+1+int64(topicLen)])
		fmt.Printf("%-10d %-8d %-5d %-6d %-6d %-8d %-10s %q\n",
			pos, total, queueID, queueOffset, bodyLen, storeTS%100000, topic, trunc(body, 24))
		pos += int64(total)
	}
}

// dumpConsumeQueue 每 20 字节一项：8 字节物理偏移 + 4 字节长度 + 8 字节 tag hash
func dumpConsumeQueue(cqPath, commitPath string, base int64, n int) {
	cqBytes, err := os.ReadFile(cqPath)
	if err != nil {
		fmt.Println("读不到 ConsumeQueue：", err)
		return
	}
	logBytes, err := os.ReadFile(commitPath)
	if err != nil {
		fmt.Println("读不到 CommitLog：", err)
		return
	}
	fmt.Printf("队列内第 N 条 → 索引位置 N×20 → ConsumeQueue 里的偏移 → 跳到 CommitLog 读本体\n\n")
	fmt.Printf("%-5s %-8s %-8s %-10s %-9s %-10s %s\n",
		"第N条", "索引位置", "偏移", "长度", "tagHash", "跳到该位置读到", "消息体前 24 字节")
	for i := 0; i < n; i++ {
		idxPos := int64(i) * cqEntrySize
		if idxPos+cqEntrySize > int64(len(cqBytes)) {
			break
		}
		phys := int64(binary.BigEndian.Uint64(cqBytes[idxPos:]))
		size := int32(binary.BigEndian.Uint32(cqBytes[idxPos+8:]))
		tag := int64(binary.BigEndian.Uint64(cqBytes[idxPos+12:]))
		if phys < 0 || phys+int64(size) > int64(len(logBytes)) {
			fmt.Printf("%-5d %-8d %-8d %-10d %-9d %s\n", base+int64(i), idxPos, phys, size, tag, "偏移越界")
			continue
		}
		// 两次绝对定位的第 2 步：按物理偏移直接读消息本体
		total := int32(binary.BigEndian.Uint32(logBytes[phys:]))
		bodyLen := int32(binary.BigEndian.Uint32(logBytes[phys+84:]))
		body := logBytes[phys+88 : phys+88+int64(bodyLen)]
		topicLen := int(logBytes[phys+88+int64(bodyLen)])
		topic := string(logBytes[phys+88+int64(bodyLen)+1 : phys+88+int64(bodyLen)+1+int64(topicLen)])
		check := "✓"
		if total != size {
			check = "✗ 长度对不上"
		}
		fmt.Printf("%-5d %-8d %-8d %-10d %-9d %-10s %q %s\n",
			base+int64(i), idxPos, phys, size, tag, topic, trunc(body, 24), check)
	}
}

func trunc(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
