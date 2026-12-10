package main

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// event 是注册中心推给订阅者的一条变更。生产实现还会带 revision，
// 这里只保留读懂机制所需的最小信息。
type event struct {
	kind string // "add" | "expire"
	name string
	addr string
}

type entry struct {
	addr   string
	expire time.Time // 最后一次续租 + TTL；过了这个点就算死
}

type registry struct {
	mu    sync.Mutex
	items map[string]map[string]*entry // 服务名 -> 地址 -> 实例
	subs  []chan event
	start time.Time
}

func newRegistry() *registry {
	return &registry{items: map[string]map[string]*entry{}, start: time.Now()}
}

func (r *registry) logf(format string, a ...any) {
	fmt.Printf("[%5.0fms] ", float64(time.Since(r.start).Microseconds())/1000)
	fmt.Printf(format+"\n", a...)
}

func (r *registry) register(name, addr string, ttl time.Duration) {
	r.mu.Lock()
	if r.items[name] == nil {
		r.items[name] = map[string]*entry{}
	}
	_, existed := r.items[name][addr]
	r.items[name][addr] = &entry{addr: addr, expire: time.Now().Add(ttl)}
	subs := append([]chan event(nil), r.subs...)
	r.mu.Unlock()
	if !existed {
		for _, s := range subs {
			s <- event{"add", name, addr} // 只在首次注册时推 add，续租不推
		}
	}
}

func (r *registry) renew(name, addr string, ttl time.Duration) {
	r.mu.Lock()
	if e, ok := r.items[name][addr]; ok {
		e.expire = time.Now().Add(ttl)
	}
	r.mu.Unlock()
}

// sweep 是租约过期的唯一裁判：谁是死实例，由它说了算。
func (r *registry) sweep(now time.Time) {
	r.mu.Lock()
	var dead []event
	for name, m := range r.items {
		for addr, e := range m {
			if now.After(e.expire) {
				delete(m, addr)
				dead = append(dead, event{"expire", name, addr})
			}
		}
	}
	subs := append([]chan event(nil), r.subs...)
	r.mu.Unlock()
	for _, d := range dead {
		for _, s := range subs {
			s <- d
		}
	}
}

func (r *registry) list(name string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for addr := range r.items[name] {
		out = append(out, addr)
	}
	sort.Strings(out)
	return out
}

func (r *registry) subscribe() chan event {
	ch := make(chan event, 16)
	r.mu.Lock()
	r.subs = append(r.subs, ch)
	r.mu.Unlock()
	return ch
}

func main() {
	const (
		ttl     = 6 * time.Second // 容忍多久没续租
		beat    = 2 * time.Second // 多久续一次
		sweepIn = 1 * time.Second // 裁判多久看一次表
	)
	r := newRegistry()
	events := r.subscribe()

	addrs := []string{"10.0.1.11:8080", "10.0.1.12:8080", "10.0.1.13:8080"}
	for _, a := range addrs { // 三个实例启动：注册 + 开始心跳
		r.register("order-api", a, ttl)
	}
	r.logf("三个实例注册完成，订阅者看到的列表：%v", r.list("order-api"))

	stop := make(chan struct{})
	const killAt = 4500 * time.Millisecond // .13 在 4.5s 卡死（模拟一次长 GC）
	go func() { // 心跳协程：每个实例每 beat 续一次
		t := time.NewTicker(beat)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				for _, a := range addrs {
					if a == addrs[2] && time.Since(r.start) > killAt {
						continue // 卡死的实例不再续租
					}
					r.renew("order-api", a, ttl)
				}
			case <-stop:
				return
			}
		}
	}()
	go func() { // 裁判协程：按 sweepIn 扫描过期
		t := time.NewTicker(sweepIn)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				r.sweep(time.Now())
			case <-stop:
				return
			}
		}
	}()

	go func() { // 订阅者：把收到的变更打印出来
		for e := range events {
			r.logf("订阅者收到 %-6s %s", e.kind, e.addr)
		}
	}()

	r.logf("实例 .13 在 4.5s 卡死（模拟一次长 GC），之后不再续租")
	time.Sleep(9 * time.Second)
	r.logf("此刻列表：%v（.13 最后一次续租在 4s，租约 10s 才到期）", r.list("order-api"))
	time.Sleep(4 * time.Second)
	r.logf("此刻列表：%v（租约到期，裁判已把它裁掉）", r.list("order-api"))
	close(stop)
	time.Sleep(100 * time.Millisecond)
}
