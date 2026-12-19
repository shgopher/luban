// 66.8 富媒体消息与文件传输：原理版（纯标准库，不依赖 Redis / 对象存储）
//
// 模拟一次 10,000,000 字节文件的分片上传：
//  1. 4,000,000 字节一片 → 3 片；
//  2. 第 1 次上传片 1 成功、片 2 断线失败；
//  3. 续传只查“已有哪些分片”，跳过已传的，只补 2 片；
//  4. 同一片重传两次：相同 sha256 覆盖，不新增分片；
//  5. 合并后校验总大小与整文件 sha256，消息只存引用不存正文。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	fileSize  = 10_000_000
	chunkSize = 4_000_000
)

type part struct {
	Size int
	SHA  string
}

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func main() {
	// 造一份确定性的 10,000,000 字节文件：第 i 字节 = (i*31+7) % 251
	data := make([]byte, fileSize)
	for i := range data {
		data[i] = byte((i*31 + 7) % 251)
	}
	var plan []int
	for off := 0; off < fileSize; off += chunkSize {
		end := off + chunkSize
		if end > fileSize {
			end = fileSize
		}
		plan = append(plan, end-off)
	}
	fmt.Printf("文件 %d B，分片 %d B → %d 片（%s）\n",
		fileSize, chunkSize, len(plan), joinInts(plan))

	parts := map[int]part{}
	chunk := func(i int) []byte {
		off := (i - 1) * chunkSize
		end := off + chunkSize
		if end > fileSize {
			end = fileSize
		}
		return data[off:end]
	}

	// 第 1 次上传：片 1 成功；片 2 模拟网络中断，服务端什么都没留下
	b1 := chunk(1)
	parts[1] = part{Size: len(b1), SHA: sha(b1)}
	fmt.Printf("第 1 次上传：片 1 成功（%d B，sha=%s），片 2 断线失败 → 已传 1/3 片（%d B）\n",
		len(b1), sha(b1)[:12], len(b1))

	// 断点续传：客户端先问服务端“哪些分片已经有了”，只补缺的
	have := []int{1}
	missing := []int{}
	for i := 1; i <= len(plan); i++ {
		if !contains(have, i) {
			missing = append(missing, i)
		}
	}
	resumeBytes := 0
	for _, i := range missing {
		b := chunk(i)
		parts[i] = part{Size: len(b), SHA: sha(b)}
		resumeBytes += len(b)
	}
	fmt.Printf("断线续传：已传分片 %v，补传 %d 片（%d B），跳过 %d B\n",
		have, len(missing), resumeBytes, len(b1))

	// 片 2 因超时被客户端重发一次：同一个 sha256 覆盖，不新增分片
	b2 := chunk(2)
	before := len(parts)
	parts[2] = part{Size: len(b2), SHA: sha(b2)}
	fmt.Printf("重传片 2（同 sha256）：分片表 %d→%d 条（幂等，不新增）\n", before, len(parts))

	// 合并 + 校验
	merged := make([]byte, 0, fileSize)
	for i := 1; i <= len(plan); i++ {
		merged = append(merged, chunk(i)...)
	}
	fullSHA := sha(merged)
	fmt.Printf("合并校验：size=%d 匹配=%v，sha256=%s… 匹配=%v\n",
		len(merged), len(merged) == fileSize, fullSHA[:16], fullSHA == sha(data))

	// 消息体只带对象引用，不带文件字节
	ref, _ := json.Marshal(map[string]any{
		"type": "file", "obj": "obj/up-1/blob", "size": fileSize, "sha256": fullSHA,
	})
	fmt.Printf("消息只存引用：%d B（文件 %d B，约省 %d×）\n",
		len(ref), fileSize, fileSize/len(ref))

	// 文件类型不看扩展名，看头 4 个字节（魔数）
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	exe := []byte("MZ\x90\x00")
	fmt.Printf("类型校验：JPEG 魔数 % x 通过=%v；改名成 .jpg 的 MZ 头通过=%v\n",
		jpeg, isJPEG(jpeg), isJPEG(exe))

	// 上传会话 24h 过期：续传时查不到会话，只能重新申请 upload_id
	fmt.Printf("会话过期：续传查 upload:up-1 → %s，动作=重新 init 拿新 upload_id\n", "空")
}

func isJPEG(b []byte) bool {
	return len(b) >= 2 && b[0] == 0xFF && b[1] == 0xD8 && len(b) >= 4 && b[2] == 0xFF
}

func joinInts(a []int) string {
	s := make([]string, len(a))
	for i, v := range a {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, " + ")
}

func contains(a []int, v int) bool {
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}
