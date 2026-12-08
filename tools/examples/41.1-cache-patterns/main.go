// 41.1 缓存模式（旁路 / 读穿 / 写穿 / 写回）的配套演示。
//
// 数据库与缓存都用 sleep 模拟固定延迟：DB 1ms、缓存 100µs。
// 程序做六件事：
//
//	① 拆一次写到底等了谁、碰了几次 DB / 缓存；
//	② 实测 200 次写的 p50 / p99；
//	③ 读路径：miss 与 hit 的延迟；
//	④ 写回模式在刷盘前崩溃，会丢多少；
//	⑤ 写穿 / 旁路「第二步失败」之后，读到的值；
//	⑥ 写回模式的 dirty 队列在写入快于刷盘时怎么涨。
package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	dbLatency    = time.Millisecond
	cacheLatency = 100 * time.Microsecond
	flushEvery   = 50 * time.Millisecond
)

// ---------- 真相源：数据库 ----------

type DB struct {
	mu   sync.Mutex
	m    map[string]string
	gets int64
	sets int64
}

func newDB() *DB { return &DB{m: map[string]string{}} }

func (d *DB) Get(k string) string {
	time.Sleep(dbLatency)
	atomic.AddInt64(&d.gets, 1)
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.m[k]
}

func (d *DB) Set(k, v string) {
	time.Sleep(dbLatency)
	atomic.AddInt64(&d.sets, 1)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.m[k] = v
}

// peek 不睡、不计数，供崩溃演示直接核对「库里到底有没有」。
func (d *DB) peek(k string) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[k]
	return v, ok
}

func (d *DB) counts() (gets, sets int64) {
	return atomic.LoadInt64(&d.gets), atomic.LoadInt64(&d.sets)
}

// ---------- 缓存 ----------

type Cache struct {
	mu      sync.Mutex
	m       map[string]string
	dirty   map[string]bool
	failSet bool // 打开后 Set 直接失败，用来演示「写库成功、写缓存失败」
	failDel bool // 打开后 Del 直接失败，用来演示「写库成功、删缓存失败」
	gets    int
	sets    int
	dels    int
}

func newCache() *Cache {
	return &Cache{m: map[string]string{}, dirty: map[string]bool{}}
}

func (c *Cache) Get(k string) (string, bool) {
	time.Sleep(cacheLatency)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gets++
	v, ok := c.m[k]
	return v, ok
}

func (c *Cache) Set(k, v string) bool {
	time.Sleep(cacheLatency)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sets++
	if c.failSet {
		return false
	}
	c.m[k] = v
	return true
}

func (c *Cache) Del(k string) bool {
	time.Sleep(cacheLatency)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dels++
	if c.failDel {
		return false
	}
	delete(c.m, k)
	return true
}

func (c *Cache) markDirty(k string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirty[k] = true
}

func (c *Cache) pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.dirty)
}

func (c *Cache) stats() (gets, sets, dels int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gets, c.sets, c.dels
}

// ---------- 四种模式 ----------

type Store struct {
	db       *DB
	cache    *Cache
	inflight int64 // 已从 dirty 摘出、还没写进 DB 的条数
}

// 旁路：应用写库，然后删除缓存（删而不是改，理由见正文）。
func (s *Store) writeAside(k, v string) {
	s.db.Set(k, v)
	s.cache.Del(k)
}

// 旁路读：缓存 miss 时由应用自己查库并回填。
func (s *Store) readAside(k string) string {
	if v, ok := s.cache.Get(k); ok {
		return v
	}
	v := s.db.Get(k)
	s.cache.Set(k, v)
	return v
}

// 读穿：调用方只调 Get，miss 后由缓存层调用注册进来的 loader。
func (s *Store) readThrough(k string, loader func(string) string) string {
	if v, ok := s.cache.Get(k); ok {
		return v
	}
	v := loader(k)
	s.cache.Set(k, v)
	return v
}

// 写穿：写库 + 同步写缓存。
func (s *Store) writeThrough(k, v string) {
	s.db.Set(k, v)
	s.cache.Set(k, v)
}

// 写回：只写缓存并记脏，返回不等数据库。
func (s *Store) writeBehind(k, v string) {
	s.cache.Set(k, v)
	s.cache.markDirty(k)
}

// flushOnce 把当前 dirty 集合整批捞出来写库；捞的时候持锁，写库时不持锁。
func (s *Store) flushOnce() int {
	s.cache.mu.Lock()
	batch := make(map[string]string, len(s.cache.dirty))
	for k := range s.cache.dirty {
		batch[k] = s.cache.m[k]
		delete(s.cache.dirty, k)
	}
	s.cache.mu.Unlock()

	atomic.AddInt64(&s.inflight, int64(len(batch)))
	defer atomic.AddInt64(&s.inflight, -int64(len(batch)))
	for k, v := range batch {
		s.db.Set(k, v)
	}
	return len(batch)
}

func (s *Store) flusher(stop <-chan struct{}, every time.Duration, flushed *int64) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			atomic.AddInt64(flushed, int64(s.flushOnce()))
		case <-stop:
			return
		}
	}
}

// ---------- 小工具 ----------

// pad 按终端显示宽度补空格：中文算 2 格，避免 %-12s 把表排歪。
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if r > 0x2e80 {
			n += 2
		} else {
			n++
		}
	}
	for ; n < w; n++ {
		s += " "
	}
	return s
}

func pcts(ds []time.Duration) (p50, p99 time.Duration) {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[len(ds)/2], ds[len(ds)*99/100]
}

func measure(n int, write func(int)) (p50, p99 time.Duration) {
	ds := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		t0 := time.Now()
		write(i)
		ds = append(ds, time.Since(t0))
	}
	return pcts(ds)
}

func main() {
	fmt.Println("== ① 一次写的路径（同一份数据，四种写法）==")
	fmt.Println(pad("模式", 16) + pad("返回前等谁", 22) + pad("DB 写次数", 12) + pad("缓存写+删", 12) + "崩溃丢数窗口")
	type row struct {
		name        string
		wait        string
		dbSets      int64
		cacheWrites int
		window      string
	}
	rows := []row{}
	{
		s := &Store{db: newDB(), cache: newCache()}
		s.writeAside("k", "v")
		_, dbs := s.db.counts()
		_, cs, cd := s.cache.stats()
		rows = append(rows, row{"Cache-Aside", "DB 写 + 删缓存", dbs, cs + cd, "无（库先落盘）"})
	}
	{
		s := &Store{db: newDB(), cache: newCache()}
		s.writeThrough("k", "v")
		_, dbs := s.db.counts()
		_, cs, _ := s.cache.stats()
		rows = append(rows, row{"Write-Through", "DB 写 + 写缓存", dbs, cs, "无（库先落盘）"})
	}
	{
		s := &Store{db: newDB(), cache: newCache()}
		s.writeBehind("k", "v")
		_, dbs := s.db.counts()
		_, cs, _ := s.cache.stats()
		rows = append(rows, row{"Write-Behind", "只等缓存", dbs, cs, "≤ 一个刷盘间隔"})
	}
	for _, r := range rows {
		fmt.Println(pad(r.name, 16) + pad(r.wait, 22) + pad(fmt.Sprint(r.dbSets), 12) + pad(fmt.Sprint(r.cacheWrites), 12) + r.window)
	}

	fmt.Println("\n== ② 写延迟：200 次写的 p50 / p99 ==")
	const n = 200
	{
		s := &Store{db: newDB(), cache: newCache()}
		p50, p99 := measure(n, func(i int) { s.writeAside(fmt.Sprint(i), "v") })
		fmt.Println(pad("Cache-Aside（写库+删缓存）", 32) + "p50 = " + pad(p50.Round(10*time.Microsecond).String(), 8) + "p99 = " + p99.Round(10*time.Microsecond).String())
	}
	{
		s := &Store{db: newDB(), cache: newCache()}
		p50, p99 := measure(n, func(i int) { s.writeThrough(fmt.Sprint(i), "v") })
		fmt.Println(pad("Write-Through（写库+写缓存）", 32) + "p50 = " + pad(p50.Round(10*time.Microsecond).String(), 8) + "p99 = " + p99.Round(10*time.Microsecond).String())
	}
	{
		s := &Store{db: newDB(), cache: newCache()}
		var flushed int64
		stop := make(chan struct{})
		go s.flusher(stop, flushEvery, &flushed)
		p50, p99 := measure(n, func(i int) { s.writeBehind(fmt.Sprint(i), "v") })
		close(stop)
		fmt.Println(pad("Write-Behind（只写缓存）", 32) + "p50 = " + pad(p50.Round(10*time.Microsecond).String(), 8) + "p99 = " + p99.Round(10*time.Microsecond).String())
	}

	fmt.Println("\n== ③ 读延迟：同一次读，旁路与读穿一样快 ==")
	{
		s := &Store{db: &DB{m: map[string]string{"k": "v"}}, cache: newCache()}
		t0 := time.Now()
		s.readAside("k")
		miss := time.Since(t0)
		t0 = time.Now()
		s.readAside("k")
		hit := time.Since(t0)
		fmt.Println(pad("Cache-Aside（应用加载）", 32) + "miss = " + pad(miss.Round(10*time.Microsecond).String(), 8) + "hit = " + hit.Round(10*time.Microsecond).String())
	}
	{
		s := &Store{db: &DB{m: map[string]string{"k": "v"}}, cache: newCache()}
		loader := func(k string) string { return s.db.Get(k) }
		t0 := time.Now()
		s.readThrough("k", loader)
		miss := time.Since(t0)
		t0 = time.Now()
		s.readThrough("k", loader)
		hit := time.Since(t0)
		fmt.Println(pad("Read-Through（缓存层加载）", 32) + "miss = " + pad(miss.Round(10*time.Microsecond).String(), 8) + "hit = " + hit.Round(10*time.Microsecond).String())
	}

	fmt.Println("\n== ④ 写回：刷盘前崩溃，丢多少 ==")
	{
		s := &Store{db: newDB(), cache: newCache()}
		var flushed int64
		stop := make(chan struct{})
		go s.flusher(stop, 200*time.Millisecond, &flushed) // 200ms 才刷第一次

		for i := 0; i < 100; i++ { // 100 次写 ≈ 10ms
			s.writeBehind(fmt.Sprintf("order-%03d", i), "已支付")
		}
		time.Sleep(50 * time.Millisecond) // 第 50ms 崩溃，离第一次刷盘还差 150ms
		close(stop)

		lost := 0
		for i := 0; i < 100; i++ {
			if _, ok := s.db.peek(fmt.Sprintf("order-%03d", i)); !ok {
				lost++
			}
		}
		fmt.Printf("崩溃时缓存里的待刷 key = %d，数据库里查不到的 = %d，已刷盘 = %d\n", s.cache.pending(), lost, atomic.LoadInt64(&flushed))

		// 不崩溃、让刷盘跑起来：同一批数据最终会落库。
		var flushed2 int64
		stop2 := make(chan struct{})
		go s.flusher(stop2, 10*time.Millisecond, &flushed2)
		time.Sleep(150 * time.Millisecond)
		close(stop2)
		fmt.Printf("若进程没崩，150ms 后待刷 key = %d，累计刷盘 = %d（含刚才那 100 条）\n", s.cache.pending(), atomic.LoadInt64(&flushed2))
	}

	fmt.Println("\n== ⑤ 第二步失败：写穿与旁路各留一个旧值 ==")
	{
		s := &Store{db: newDB(), cache: newCache()}
		s.writeThrough("sku-1", "价 99")
		s.cache.failSet = true // 写库成功、写缓存失败
		s.writeThrough("sku-1", "价 89")
		v, _ := s.cache.Get("sku-1")
		fmt.Printf("写穿：库里=%q，缓存里=%q，读到的=%q\n", s.db.Get("sku-1"), v, s.readAside("sku-1"))
	}
	{
		s := &Store{db: newDB(), cache: newCache()}
		s.cache.Set("sku-1", "价 99") // 先有一份旧缓存
		s.cache.failDel = true       // 写库成功、删缓存失败
		s.writeAside("sku-1", "价 89")
		v, _ := s.cache.Get("sku-1")
		fmt.Printf("旁路：库里=%q，缓存里=%q，读到的=%q\n", s.db.Get("sku-1"), v, s.readAside("sku-1"))
	}

	fmt.Println("\n== ⑥ 写回：刷盘跟不上写入，dirty 队列怎么涨 ==")
	{
		s := &Store{db: newDB(), cache: newCache()}
		var flushed int64
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			s.flusher(stop, 10*time.Millisecond, &flushed)
			close(done)
		}()

		const writes = 4000 // 4000 × 100µs ≈ 400ms，写入速率约 10000 条/秒
		written := make(chan struct{})
		go func() {
			for i := 0; i < writes; i++ {
				s.writeBehind(fmt.Sprintf("metric-%04d", i), "1")
			}
			close(written)
		}()

		time.Sleep(300 * time.Millisecond) // 写入进行中取快照
		pending := s.cache.pending()
		inflight := atomic.LoadInt64(&s.inflight)
		f := atomic.LoadInt64(&flushed)
		fmt.Printf("第 300ms：待刷 %d + 正在刷 %d + 已刷 %d = 未落库 %d 条（刷盘能力约 1000 条/秒）\n",
			pending, inflight, f, pending+int(inflight)+int(f))

		<-written
		close(stop)
		<-done
		fmt.Printf("写入结束后仍有 %d 条没落库（共写入 %d 条，刷盘只完成 %d 条，队列没有上限）\n",
			s.cache.pending(), writes, atomic.LoadInt64(&flushed))
	}
}
