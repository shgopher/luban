package main

import "fmt"

// snap 是某一修订号上的全量状态；etcd 的快照存的也是「这一刻的整个库 + 修订号」。
type snap struct {
	rev   int
	items map[string]string
}

func main() {
	kv := map[string]string{}
	rev := 0
	put := func(k, v string) {
		rev++
		kv[k] = v
		fmt.Printf("rev %d PUT %s=%s -> key=%s newkey=%q\n",
			rev, k, v, kv["/demo/key"], kv["/demo/newkey"])
	}

	put("/demo/key", "v4")

	// 拍快照：把此刻所有键值拷一份，记下修订号。
	s := snap{rev: rev, items: map[string]string{}}
	for k, v := range kv {
		s.items[k] = v
	}
	fmt.Printf("SNAPSHOT rev=%d key=%s newkey=%q\n",
		s.rev, s.items["/demo/key"], s.items["/demo/newkey"])

	// 快照之后继续写，这些写入不在快照文件里。
	put("/demo/key", "after-snapshot")
	put("/demo/newkey", "新增")

	// 恢复：把整个库换回快照那一刻，之后的写入消失。
	kv = s.items
	rev = s.rev
	fmt.Printf("RESTORE rev=%d key=%s newkey=%q\n",
		rev, kv["/demo/key"], kv["/demo/newkey"])
}