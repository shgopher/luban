package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// 三种访问语义的最小对照：同一台机器、同一组输入，只看“怎么改”。
func main() {
	root, _ := os.MkdirTemp("", "sem101-")
	defer os.RemoveAll(root)

	// 块：按字节偏移改 4 字节，其余 12 字节不动。
	b := []byte("abcdefghijklmnop")
	copy(b[4:8], "WXYZ")
	fmt.Printf("block: %s | write=4B offset=4\n", b)

	// 文件：路径是入口，目录树由应用自己组织。
	dir := filepath.Join(root, "uploads", "2026")
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("world"), 0644)
	ents, _ := os.ReadDir(filepath.Join(root, "uploads"))
	a, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	fmt.Printf("file: uploads/2026/a.txt=%s | entries=%d\n", a, len(ents))

	// 对象：API 只有整对象 PUT/GET；改 1 字节也要重传整个值。
	os.MkdirAll(filepath.Join(root, "objects"), 0755)
	key := filepath.Join(root, "objects", "k")
	os.WriteFile(key, []byte("hello"), 0644)
	os.WriteFile(key, []byte("hellX"), 0644)
	v, _ := os.ReadFile(key)
	fmt.Printf("object: GET k=%s | PUT=2 bytes=10 in-place=NO\n", v)
}
