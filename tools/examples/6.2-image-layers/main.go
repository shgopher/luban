// 6.2 原理版：用真实文件演示分层视图、whiteout 遮蔽与 copy-up 整文件拷贝。
// 不依赖内核 overlay 挂载；生产版在 raw/remote-docker-ubuntu.txt 用真 overlayfs 验证。
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	base, err := os.MkdirTemp("", "luban62-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(base)

	lower := filepath.Join(base, "lower")
	upper := filepath.Join(base, "upper")
	os.MkdirAll(lower, 0755)
	os.MkdirAll(upper, 0755)

	// 下层：两个只读文件；上层：一个 whiteout 标记与一个新文件。
	os.WriteFile(filepath.Join(lower, "app.conf"), make([]byte, 4096), 0644)
	os.WriteFile(filepath.Join(lower, "data.bin"), make([]byte, 1<<20), 0644)
	os.WriteFile(filepath.Join(upper, ".wh.old.log"), nil, 0644)
	os.WriteFile(filepath.Join(upper, "new.txt"), []byte("upper\n"), 0644)

	view := func(name string) string {
		if _, e := os.Stat(filepath.Join(upper, ".wh."+name)); e == nil {
			return "已删除（whiteout 遮蔽）"
		}
		for _, dir := range []string{upper, lower} {
			if st, e := os.Stat(filepath.Join(dir, name)); e == nil {
				return fmt.Sprintf("%s，%d 字节", filepath.Base(dir), st.Size())
			}
		}
		return "不存在"
	}
	for _, n := range []string{"app.conf", "old.log", "new.txt", "data.bin"} {
		fmt.Printf("视图 %-9s -> %s\n", n, view(n))
	}

	// copy-up：写下层文件前，先把整个文件拷到 upperdir，再追加 1 字节。
	b, _ := os.ReadFile(filepath.Join(lower, "data.bin"))
	os.WriteFile(filepath.Join(upper, "data.bin"), b, 0644)
	f, _ := os.OpenFile(filepath.Join(upper, "data.bin"), os.O_APPEND|os.O_WRONLY, 0644)
	f.Write([]byte("x"))
	f.Close()

	ls, _ := os.Stat(filepath.Join(lower, "data.bin"))
	us, _ := os.Stat(filepath.Join(upper, "data.bin"))
	fmt.Printf("copy-up 后 lower/data.bin=%d upper/data.bin=%d\n", ls.Size(), us.Size())
	fmt.Printf("copy-up 后 app.conf 仍来自 %s\n", view("app.conf"))
}
