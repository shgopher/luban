// 原理版：只用一个 map 当数据层、一个 map 当元数据层，演示
// 「数据先落盘、元数据后提交」为什么能避免读到空洞。
package main

import "fmt"

type store struct {
	blobs map[string]string // 数据层：objectID -> 字节，先写这里
	meta  map[string]string // 元数据层：key -> objectID，提交后对象才可见
}

func (s *store) putData(id, body string) {
	s.blobs[id] = body
}

func (s *store) commit(key, id string) {
	s.meta[key] = id
}

func (s *store) get(key string) (string, bool) {
	id, ok := s.meta[key]
	if !ok {
		return "", false
	}
	return s.blobs[id], true
}

// gc 只回收没有任何 key 指向的数据块；提交前崩溃留下的块叫孤儿。
func (s *store) gc() int {
	used := make(map[string]bool)
	for _, id := range s.meta {
		used[id] = true
	}
	removed := 0
	for id := range s.blobs {
		if !used[id] {
			delete(s.blobs, id)
			removed++
		}
	}
	return removed
}

func (s *store) show(step int, what string) {
	body, ok := s.get("alpha")
	vis := "NOT_FOUND"
	if ok {
		vis = fmt.Sprintf("%s (%d bytes)", body, len(body))
	}
	fmt.Printf("%2d %-28s alpha=%-16s blobs=%d meta=%d\n",
		step, what, vis, len(s.blobs), len(s.meta))
}

func main() {
	s := &store{blobs: map[string]string{}, meta: map[string]string{}}

	s.putData("d-a", "hello")
	s.show(1, "PUT alpha 数据落盘 d-a")

	s.show(2, "提交前 GET alpha")

	s.commit("alpha", "d-a")
	s.show(3, "COMMIT alpha -> d-a")

	s.putData("d-b", "data")
	s.show(4, "PUT beta 后崩溃，未提交")

	s.show(5, "覆盖前 GET alpha")

	s.putData("d-a2", "world")
	s.show(6, "新版本 d-a2 落盘，未提交")
	s.show(7, "新版本提交前 GET alpha")

	s.commit("alpha", "d-a2")
	s.show(8, "COMMIT alpha -> d-a2")

	fmt.Printf(" 9 GC 回收孤儿 %d 块（d-a 和 d-b）\n", s.gc())
	s.show(10, "GC 之后 GET alpha")
}
