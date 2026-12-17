// 原理版：用真实文件实现「快照 + 时间旅行 + 乐观并发」的最小表格式。
// 数据文件只追加不改写；meta.json 里的 Snaps 是一份份不可变的「文件清单」。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type File struct {
	Path, Part string
	Rows       int
}
type Snap struct {
	ID    int
	Files []File
}
type Meta struct {
	Version, Current int
	Snaps            []Snap
}

var seq int

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func load(dir string) Meta {
	var m Meta
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		must(json.Unmarshal(b, &m))
	}
	return m
}

// commit 只在版本号没变时替换 meta.json；变了返回 false，相当于 catalog 的 CAS。
func commit(dir string, base int, m Meta) bool {
	if load(dir).Version != base {
		return false
	}
	m.Version = base + 1
	b, _ := json.MarshalIndent(m, "", " ")
	tmp := filepath.Join(dir, "meta.json.tmp")
	must(os.WriteFile(tmp, b, 0644))
	must(os.Rename(tmp, filepath.Join(dir, "meta.json")))
	return true
}

// read 只读某个快照的清单，不看目录；这就是时间旅行与快照隔离的由来。
func read(dir string, sid int) int {
	n := 0
	for _, f := range load(dir).Snaps[sid-1].Files {
		n += f.Rows
	}
	return n
}

// appendRows 先写不可变数据文件；提交冲突时重读最新清单，只重算清单，不重写数据。
func appendRows(dir, part string, rows int, base *Meta) (int, int) {
	meta := load(dir)
	if base != nil {
		meta = *base // 模拟另一个写入者：手里还是旧版本
	}
	seq++
	f := File{fmt.Sprintf("data/dt=%s/part-%d.jsonl", part, seq), part, rows}
	must(os.MkdirAll(filepath.Join(dir, "data/dt="+part), 0755))
	must(os.WriteFile(filepath.Join(dir, f.Path), []byte(fmt.Sprintf("%d 行数据\n", rows)), 0644))
	for attempt := 1; ; attempt++ {
		id := len(meta.Snaps) + 1
		var cur []File // 当前快照的清单；空表时是空的
		if meta.Current > 0 {
			cur = append(cur, meta.Snaps[meta.Current-1].Files...)
		}
		meta.Snaps = append(meta.Snaps, Snap{id, append(cur, f)})
		meta.Current = id
		if commit(dir, meta.Version, meta) {
			return id, attempt
		}
		meta = load(dir) // 冲突：别人先提交了，重读最新版本再挂我的文件
	}
}

func main() {
	dir, _ := os.MkdirTemp("", "mini-lake-")
	defer os.RemoveAll(dir)
	s1, _ := appendRows(dir, "2026-10-01", 3, nil)
	pinned := read(dir, s1)
	s2, _ := appendRows(dir, "2026-10-02", 2, nil)
	fmt.Printf("s%d=%d 行，s%d=%d 行；读者固定 s%d 仍读到 %d 行\n",
		s1, read(dir, s1), s2, read(dir, s2), s1, pinned)
	stale := load(dir)
	a, attA := appendRows(dir, "2026-10-03", 1, nil)
	b, attB := appendRows(dir, "2026-10-04", 1, &stale)
	fmt.Printf("并发：base v%d；A=s%d(第%d次成功)，B=s%d(第%d次成功)；最终 %d 行\n",
		stale.Version, a, attA, b, attB, read(dir, load(dir).Current))
	fmt.Printf("时间旅行：s%d=%d 行，s%d=%d 行\n", s1, read(dir, s1), s2, read(dir, s2))
}
