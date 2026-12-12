// 41.4 原理版：缓存一致性就是「谁先谁后」加「回填会不会晚到」。
//
// 两个 map 分别扮演数据库和缓存，没有 Redis、没有 MySQL，go run . 直接跑。
// 时间用真实 sleep 造出来，每步打印 +Nms，正文的手算表就是照这个时间轴写的。
//
// 五个场景：
//   ① 先删缓存 → 写库     窗口最大
//   ② 先写库 → 删缓存     窗口变小，但回填可能晚于删除
//   ③ 写库 → 删 → 延迟 T 再删   第二次删除兜住晚到的回填
//   ④ 写库 → 更新缓存（双写）两个写并发时顺序会反
//   ⑤ 版本号 CAS 回填     旧版本的回填直接被拒
package main

import (
	"fmt"
	"sync"
	"time"
)

type row struct {
	Price   int
	Version int
}

// store 同时被数据库和缓存使用；加锁是因为会有 goroutine 并发读写。
type store struct {
	mu sync.Mutex
	m  map[string]row
}

func newStore(init map[string]row) *store { return &store{m: init} }

func (s *store) get(key string) (row, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[key]
	return v, ok
}

func (s *store) set(key string, v row) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = v
}

func (s *store) del(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
}

var t0 = time.Now()

func logf(step string, f string, a ...any) {
	fmt.Printf("  +%-4d %-26s %s\n", time.Since(t0).Milliseconds(), step, fmt.Sprintf(f, a...))
}

// readThrough 是一次读完再回填的读请求：先查缓存，miss 就读库，
// 读到之后再「慢吞吞地」写回缓存 —— 回填慢正是所有脏值的来源。
func readThrough(db, cache *store, key string) {
	if v, hit := cache.get(key); hit {
		logf("读: 命中", "cache price=%d ver=%d", v.Price, v.Version)
		return
	}
	logf("读: miss", "去库里查")
	v, _ := db.get(key)
	logf("读: 读到", "db price=%d ver=%d", v.Price, v.Version)
	time.Sleep(10 * time.Millisecond) // 反序列化 + 写缓存 + 网络，10ms 不算慢
	cache.set(key, v)
	logf("读: 回填", "cache price=%d ver=%d", v.Price, v.Version)
}

// run 跑一个场景：写请求在 5ms 后开始改写，读请求在写库过程中到达。
// 数据库初始是 price=89 ver=2，写请求把它改成 price=79 ver=3。
func run(name string, write func(db, cache *store, key string)) {
	t0 = time.Now()
	db := newStore(map[string]row{"product:42": {Price: 89, Version: 2}})
	cache := newStore(map[string]row{})
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		write(db, cache, "product:42")
	}()

	time.Sleep(5 * time.Millisecond) // 读请求在写请求开始之后才到
	readThrough(db, cache, "product:42")

	wg.Wait()
	time.Sleep(80 * time.Millisecond) // 等延迟删除、晚到的回填都跑完

	d, _ := db.get("product:42")
	c, hit := cache.get("product:42")
	verdict := "✓ 一致：下次读不会读到旧值"
	if hit && c.Version != d.Version {
		verdict = "✗ 脏：缓存停在旧版本，直到 TTL 或下一次写"
	}
	cs := "<空>（下次读会回源）"
	if hit {
		cs = fmt.Sprintf("price=%d ver=%d", c.Price, c.Version)
	}
	fmt.Printf("%s\n  → db price=%d ver=%d | cache %s | %s\n\n",
		name, d.Price, d.Version, cs, verdict)
}

func main() {
	fmt.Println("=== 同一组并发时序，五种写法（+Nms 是相对写请求开始的时间）===")
	fmt.Println()

	// ① 先删缓存，再写库：删完到写完之间，任何 miss 的读都会把旧值回填进来
	run("① 先删缓存 → 写库", func(db, cache *store, key string) {
		cache.del(key)
		logf("写: 删缓存", "DEL %s", key)
		time.Sleep(20 * time.Millisecond) // 写库耗时：事务 + 网络
		db.set(key, row{Price: 79, Version: 3})
		logf("写: 写库完成", "db price=79 ver=3")
	})

	// ② 先写库，再删缓存：窗口变短，但读请求的回填可能晚于这次删除
	run("② 先写库 → 删缓存", func(db, cache *store, key string) {
		time.Sleep(8 * time.Millisecond) // 等读请求先把旧值读走
		db.set(key, row{Price: 79, Version: 3})
		logf("写: 写库完成", "db price=79 ver=3")
		cache.del(key)
		logf("写: 删缓存", "DEL %s", key)
	})

	// ③ 延迟双删：删两次，第二次等到「晚到的回填」落地之后再删
	run("③ 写库 → 删 → 延迟再删(T=40ms)", func(db, cache *store, key string) {
		time.Sleep(2 * time.Millisecond)
		db.set(key, row{Price: 79, Version: 3})
		logf("写: 写库完成", "db price=79 ver=3")
		cache.del(key)
		logf("写: 第一次删", "DEL %s", key)
		time.Sleep(40 * time.Millisecond)
		cache.del(key)
		logf("写: 第二次删", "DEL %s（兜住晚到的回填）", key)
	})

	// ④ 双写：两个写请求各自「写库 + 更新缓存」，两步的顺序会互相错开
	run("④ 写库 → 更新缓存（双写）", func(db, cache *store, key string) {
		go func() { // 写 A：写库早，更新缓存晚
			time.Sleep(2 * time.Millisecond)
			db.set(key, row{Price: 79, Version: 3})
			logf("写A: 写库", "db price=79 ver=3")
			time.Sleep(30 * time.Millisecond)
			cache.set(key, row{Price: 79, Version: 3})
			logf("写A: 更新缓存", "cache price=79 ver=3")
		}()
		time.Sleep(10 * time.Millisecond)
		db.set(key, row{Price: 69, Version: 4}) // 写 B：写库晚
		logf("写B: 写库", "db price=69 ver=4")
		cache.set(key, row{Price: 69, Version: 4}) // 但更新缓存早
		logf("写B: 更新缓存", "cache price=69 ver=4")
		time.Sleep(40 * time.Millisecond)
	})

	// ⑤ 版本号 CAS 回填：回填前先比版本，比自己新的值不覆盖
	runCAS()
}

// runCAS 的关键时序：慢读先读到旧值，快读在新值落库之后读到新值并先回填；
// 慢读晚到的回填如果照写，就把新值盖成旧值 —— 比版本号正好拦住这一步。
func runCAS() {
	t0 = time.Now()
	db := newStore(map[string]row{"product:42": {Price: 89, Version: 2}})
	cache := newStore(map[string]row{})
	var wg sync.WaitGroup

	// 写请求：8ms 时写库并删缓存（和图②一样）
	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(8 * time.Millisecond)
		db.set("product:42", row{Price: 79, Version: 3})
		logf("写: 写库完成", "db price=79 ver=3")
		cache.del("product:42")
		logf("写: 删缓存", "DEL product:42")
	}()

	// 慢读：5ms 到达、读到旧值，回填前要花 25ms
	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(5 * time.Millisecond)
		old, _ := db.get("product:42")
		logf("慢读: 读到", "db price=%d ver=%d（旧值）", old.Price, old.Version)
		time.Sleep(25 * time.Millisecond)
		if cur, exists := cache.get("product:42"); exists && cur.Version >= old.Version {
			logf("慢读: 放弃回填", "缓存里已有 ver=%d，比我的 ver=%d 新", cur.Version, old.Version)
		} else {
			cache.set("product:42", old)
			logf("慢读: 回填", "cache price=%d ver=%d", old.Price, old.Version)
		}
	}()

	// 快读：12ms 到达（写库已提交、缓存已删），读到新值，2ms 就回填完
	time.Sleep(12 * time.Millisecond)
	if _, hit := cache.get("product:42"); !hit {
		fresh, _ := db.get("product:42")
		logf("快读: 读到", "db price=%d ver=%d（新值）", fresh.Price, fresh.Version)
		time.Sleep(2 * time.Millisecond)
		if cur, exists := cache.get("product:42"); !exists || cur.Version < fresh.Version {
			cache.set("product:42", fresh)
			logf("快读: 回填", "cache price=%d ver=%d", fresh.Price, fresh.Version)
		}
	}

	wg.Wait()
	time.Sleep(80 * time.Millisecond)

	d, _ := db.get("product:42")
	c, hit := cache.get("product:42")
	verdict := "✓ 一致"
	if hit && c.Version != d.Version {
		verdict = "✗ 脏"
	}
	cs := "<空>（下次读会回源）"
	if hit {
		cs = fmt.Sprintf("price=%d ver=%d", c.Price, c.Version)
	}
	fmt.Printf("⑤ 版本号 CAS 回填\n  → db price=%d ver=%d | cache %s | %s\n\n", d.Price, d.Version, cs, verdict)
}
