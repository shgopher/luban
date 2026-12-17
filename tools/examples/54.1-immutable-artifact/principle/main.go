package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// treeDigest 计算目录的内容哈希：只把「相对路径 + 长度 + 内容」算进去，
// 不算 mtime / 属主——它们不决定内容，却会让同一份内容算出不同身份。
func treeDigest(root string) string {
	var files []string
	filepath.Walk(root, func(p string, _ os.FileInfo, _ error) error {
		files = append(files, p)
		return nil
	})
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil { // 目录项不是普通文件（或没权限）就跳过
			continue
		}
		rel, _ := filepath.Rel(root, f)
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(b))
		h.Write(b)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func build(dir string, override ...string) string {
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "order"), []byte("ELF 1.2.0"), 0o644)
	os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("listen: 8080\n"), 0o644)
	if len(override) > 0 { // 模拟「只改了一个配置」的重建
		os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(override[0]), 0o644)
	}
	return treeDigest(dir)
}

func main() {
	tmp, _ := os.MkdirTemp("", "artifact")
	defer os.RemoveAll(tmp)

	a := build(filepath.Join(tmp, "build-a"))
	b := build(filepath.Join(tmp, "build-b"))
	c := build(filepath.Join(tmp, "build-c"), "listen: 8081\n")

	fmt.Println("① 同一份源码，三次构建")
	fmt.Printf("   build-a %s\n   build-b %s\n   build-c %s（app.yaml 改了一行）\n", a, b, c)
	fmt.Printf("   a == b ？%v；a == c ？%v\n\n", a == b, a == c)

	fmt.Println("② tag 1.2.0 的推送历史")
	for i, d := range []string{a, c} {
		fmt.Printf("   push #%d → %s\n", i+1, d)
	}
	fmt.Println("   同一个 tag，两个 digest：回滚时拿到哪个取决于时间\n")

	envs := map[string]string{"dev": a, "staging": a, "prod": c}
	fmt.Println("③ 环境核对（基准 = staging 测试过的 digest）")
	fmt.Printf("   %-8s %-20s %s\n", "ENV", "DIGEST", "VERDICT")
	bad := 0
	for _, env := range []string{"dev", "staging", "prod"} {
		verdict := "ok"
		if envs[env] != a {
			verdict = "NOT THE TESTED BYTES"
			bad++
		}
		fmt.Printf("   %-8s %-20s %s\n", env, envs[env][:19], verdict)
	}
	fmt.Printf("\n   需要重新测试的环境：%d（用 digest 晋升时恒为 0）\n", bad)
	if bad > 0 {
		os.Exit(1)
	}
}
