// 7.4 原理版：三种配置注入方式在“配置改了”之后的差别。
// 只用 Go 标准库，不装 Kubernetes 也能跑；三条账的数字可以手算核对。
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func writeFile(p, s string) {
	if err := os.WriteFile(p, []byte(s), 0644); err != nil {
		panic(err)
	}
}

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func main() {
	root, err := os.MkdirTemp("", "luban74-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)

	// 配置只有两个版本：v1 是 info，v2 是 debug。
	v1, v2 := "info", "debug"

	// 账1：env 注入。进程启动时把值拷进自己的环境快照，之后 ConfigMap 改了也看不到。
	envAtStart := v1
	fmt.Printf("账1 env 注入：启动值=%s，改成 %s 后进程看到=%s\n", envAtStart, v2, envAtStart)

	// 账2：卷挂载。kubelet 把整个 ..data 目录原子换成新版本；文件会变，但进程只在启动时读一次。
	dirV1 := filepath.Join(root, "..data_v1")
	dirV2 := filepath.Join(root, "..data_v2")
	os.MkdirAll(dirV1, 0755)
	os.MkdirAll(dirV2, 0755)
	writeFile(filepath.Join(dirV1, "LOG_LEVEL"), v1)
	writeFile(filepath.Join(dirV2, "LOG_LEVEL"), v2)
	link := filepath.Join(root, "config")
	if err := os.Symlink(dirV1, link); err != nil {
		panic(err)
	}
	procCache := readFile(filepath.Join(link, "LOG_LEVEL")) // 启动时读一次，存进进程内变量
	os.Remove(link)
	os.Symlink(dirV2, link) // kubelet 原子替换 symlink
	fmt.Printf("账2 卷挂载：文件=%s，进程缓存=%s → 文件更新≠进程重读\n",
		readFile(filepath.Join(link, "LOG_LEVEL")), procCache)

	// 账3：subPath 挂载。bind 的是当时那个具体文件，kubelet 换目录它不跟着换。
	sub := filepath.Join(root, "subpath-LOG_LEVEL")
	writeFile(sub, v1)
	fmt.Printf("账3 subPath：文件仍是=%s，改成 %s 后不更新\n", readFile(sub), v2)

	// 账4：Secret 的 base64 只是编码，不是加密。
	plain := "db-password-123"
	encoded := base64.StdEncoding.EncodeToString([]byte(plain))
	decoded, _ := base64.StdEncoding.DecodeString(encoded)
	fmt.Printf("账4 Secret：原文=%s → base64=%s → 解码=%s（可逆=不是加密）\n",
		plain, encoded, string(decoded))

	// 账5：配置指纹。内容变 → 哈希变 → Pod 模板变 → 触发滚动；哈希相同则什么都不做。
	h1 := fmt.Sprintf("%x", sha256.Sum256([]byte(v1)))[:8]
	h2 := fmt.Sprintf("%x", sha256.Sum256([]byte(v2)))[:8]
	fmt.Printf("账5 指纹：v1=%s v2=%s 相同=%t\n", h1, h2, strings.EqualFold(h1, h2))
}
