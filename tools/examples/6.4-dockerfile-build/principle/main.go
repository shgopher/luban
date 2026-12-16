package main

import (
	"crypto/sha256"
	"fmt"
)

// 教学版缓存键：父层 key 与指令文本拼起来取 sha256 前 8 位。
// 真实 BuildKit 还会把 COPY 的文件内容和构建参数算进去，见本节生产版。
func layerKey(parent, instruction string) string {
	sum := sha256.Sum256([]byte(parent + "|" + instruction))
	return fmt.Sprintf("%x", sum[:])[:8]
}

func build(changeSource bool) []string {
	steps := []string{
		"FROM golang:1.24-alpine",
		"COPY go.mod go.sum ./",
		"RUN --mount=type=cache go mod download",
		"COPY main.go ./",
	}
	if changeSource {
		steps[3] = "COPY main.go ./ # v2"
	}
	keys := make([]string, 0, len(steps))
	parent := ""
	for i, step := range steps {
		parent = layerKey(parent, step)
		keys = append(keys, fmt.Sprintf("L%d key=%s", i+1, parent))
	}
	return keys
}

func main() {
	first := build(false)
	second := build(true)
	fmt.Println("第一次构建：")
	for _, line := range first {
		fmt.Println(line)
	}
	fmt.Println("改一行 main.go 后：")
	for i, line := range second {
		status := "CACHED"
		if line != first[i] {
			status = "MISS"
		}
		fmt.Printf("%s %s\n", line, status)
	}
}
