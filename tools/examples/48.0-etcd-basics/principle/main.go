// 48.0 原理版：一个最小化的 etcd——KV + 全局 revision + watch + 租约。
// 它不联网、不落盘，只回答一个问题：这三个机制「怎么动」。
package main

import (
	"fmt"
	"sync"
	"time"
)

type event struct {
	rev     int64
	key     string
	val     string
	deleted bool
}

type store struct {
	mu      sync.Mutex
	data    map[string]string
	rev     int64             // 全局修订号：每一次写（put/删/租约到期删）都占一个号
	history map[int64][]event // 每个修订号上发生过什么（这是 watch 能「补放历史」的底子）
	watch   []chan event
}

func newStore() *store {
	return &store{data: map[string]string{}, history: map[int64][]event{}}
}

func (s *store) put(k, v string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rev++
	e := event{rev: s.rev, key: k, val: v}
	s.data[k] = v
	s.history[s.rev] = append(s.history[s.rev], e)
	for _, ch := range s.watch {
		ch <- e
	}
	return s.rev
}

// getAt：读指定修订号时的值；rev=0 表示读最新值
func (s *store) getAt(k string, rev int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev == 0 {
		return s.data[k]
	}
	found := ""
	for r := int64(1); r <= rev; r++ { // 从头扫到 rev，最后一次写就是当时的值
		for _, e := range s.history[r] {
			if e.key == k {
				if e.deleted {
					found = ""
				} else {
					found = e.val
				}
			}
		}
	}
	return found
}

// watchFrom：从 from 之后开始看。先把漏掉的历史补放一遍，再跟进新事件。
func (s *store) watchFrom(from int64) chan event {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan event, 16)
	for r := from + 1; r <= s.rev; r++ {
		for _, e := range s.history[r] {
			ch <- e
		}
	}
	s.watch = append(s.watch, ch)
	return ch
}

// lease：TTL 到期没人续约，存储端替你删掉挂在这个租约上的 key——删除也占一个修订号
func (s *store) lease(ttl time.Duration, k string) {
	time.AfterFunc(ttl, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.rev++
		e := event{rev: s.rev, key: k, deleted: true}
		delete(s.data, k)
		s.history[s.rev] = append(s.history[s.rev], e)
		for _, ch := range s.watch {
			ch <- e
		}
	})
}

func main() {
	s := newStore()

	fmt.Println("=== 一、revision：每一次写都占一个全局编号 ===")
	r1 := s.put("/cfg/timeout", "500ms")
	fmt.Printf("put /cfg/timeout = 500ms   -> rev=%d\n", r1)
	r2 := s.put("/cfg/timeout", "5000ms")
	fmt.Printf("put /cfg/timeout = 5000ms  -> rev=%d\n", r2)
	fmt.Printf("get /cfg/timeout --rev=%d   -> %s   （旧值还在历史里）\n", r1, s.getAt("/cfg/timeout", r1))

	fmt.Println("\n=== 二、watch：从哪个修订号开始看，漏掉的事件就补放哪些 ===")
	ch := s.watchFrom(0) // 这个观察者从第 0 号之后开始：先补放 1..3 的历史
	fmt.Println("（新观察者上线，先收到补放的历史事件）")
	for i := 0; i < 2; i++ {
		e := <-ch
		fmt.Printf("  rev=%d PUT %s = %s\n", e.rev, e.key, e.val)
	}
	go func() { // 同时另一个人在写
		time.Sleep(100 * time.Millisecond)
		s.put("/cfg/retry", "2")
	}()
	e := <-ch
	fmt.Println("补放完毕，跟进新写入：")
	fmt.Printf("  rev=%d PUT %s = %s\n", e.rev, e.key, e.val)

	fmt.Println("\n=== 三、lease：到期不续约，存储端替你删 ===")
	s.lease(2*time.Second, "/sd/order-svc/A")
	s.put("/sd/order-svc/A", "10.0.0.7:9000")
	fmt.Println("TTL=2s 的租约授予，key 挂上去：/sd/order-svc/A = 10.0.0.7:9000")
	fmt.Printf("get /sd/order-svc/A        -> %s\n", s.getAt("/sd/order-svc/A", 0))
	fmt.Println("（睡 2.5 秒，没有任何人续约）")
	time.Sleep(2500 * time.Millisecond)
	de := <-ch // 挂着的观察者会看到存储端替你删的这一次写
	fmt.Printf("  rev=%d DELETE %s   （租约到期，存储端删的）\n", de.rev, de.key)
	fmt.Printf("get /sd/order-svc/A        -> %q   （key 自己消失了）\n", s.getAt("/sd/order-svc/A", 0))
}
