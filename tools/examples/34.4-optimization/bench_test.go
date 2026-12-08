package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---------- 池化：4KB buffer 分配 vs 复用 ----------

// byteSink 让编译器不能把分配优化掉：分配出来的 buffer 必须真的存在。
var byteSink []byte

func BenchmarkMake4K(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf := make([]byte, 4096)
		buf[0] = byte(i)
		byteSink = buf
	}
}

func BenchmarkMake64(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf := make([]byte, 64)
		buf[0] = byte(i)
		byteSink = buf
	}
}

func BenchmarkPool64(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p := smallPool.Get().(*[]byte)
		buf := *p
		buf[0] = byte(i)
		byteSink = buf
		smallPool.Put(p)
	}
}

var smallPool = sync.Pool{New: func() any {
	buf := make([]byte, 64)
	return &buf
}}

var pool = sync.Pool{New: func() any {
	buf := make([]byte, 4096)
	return &buf
}}

func BenchmarkPool4K(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p := pool.Get().(*[]byte)
		buf := *p
		buf[0] = byte(i)
		byteSink = buf
		pool.Put(p)
	}
}

// ---------- 并发：三种自增的争用成本 ----------

type MutexCounter struct {
	mu sync.Mutex
	n  int64
}

func (c *MutexCounter) Inc() {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

// ShardedCounter 把计数拆成 64 份，每个 goroutine 领一个固定分片。
// 这是“按 key 分片”的模型：不同 key 落在不同锁上，争用被拆开。
const shards = 64

type ShardedCounter struct {
	mu   [shards]sync.Mutex
	n    [shards]int64
	next atomic.Uint64
}

func (c *ShardedCounter) Shard() int { return int((c.next.Add(1) - 1) % shards) }

func (c *ShardedCounter) Inc(s int) {
	c.mu[s].Lock()
	c.n[s]++
	c.mu[s].Unlock()
}

// paddedShard 把每个分片填到 64 字节，避免相邻分片落在同一条缓存行上。
type paddedShard struct {
	mu sync.Mutex
	n  int64
	_  [40]byte
}

type PaddedShardedCounter struct {
	s    [shards]paddedShard
	next atomic.Uint64
}

func (c *PaddedShardedCounter) Shard() int { return int((c.next.Add(1) - 1) % shards) }

func (c *PaddedShardedCounter) Inc(s int) {
	c.s[s].mu.Lock()
	c.s[s].n++
	c.s[s].mu.Unlock()
}

type AtomicCounter struct{ n atomic.Int64 }

func (c *AtomicCounter) Inc() { c.n.Add(1) }

var (
	mc MutexCounter
	sc ShardedCounter
	pc PaddedShardedCounter
	ac AtomicCounter
)

func BenchmarkCounterMutex(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			mc.Inc()
		}
	})
}

func BenchmarkCounterSharded(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		s := sc.Shard() // 每个 goroutine 只领一次分片，之后不碰共享状态
		for pb.Next() {
			sc.Inc(s)
		}
	})
}

func BenchmarkCounterShardedPadded(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		s := pc.Shard()
		for pb.Next() {
			pc.Inc(s)
		}
	})
}

func BenchmarkCounterAtomic(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			ac.Inc()
		}
	})
}

// ---------- 并发：这段循环里有“等”吗 ----------

type srcRow struct {
	ID    int
	Name  string
	Score int
}

type viewRow struct {
	ID    int
	Name  string
	Score int
}

var (
	srcRows = make([]srcRow, 20000)
	outRows = make([]viewRow, 20000)
)

func init() {
	for i := range srcRows {
		srcRows[i] = srcRow{ID: i, Name: "miner", Score: i}
	}
}

// convert 是纯 CPU 转换：没有网络、磁盘、锁，也没有任何“等”。
func convert(r srcRow) viewRow { return viewRow{r.ID, r.Name, r.Score} }

func BenchmarkMapSerial(b *testing.B) {
	for i := 0; i < b.N; i++ {
		for j := range srcRows {
			outRows[j] = convert(srcRows[j])
		}
	}
}

func BenchmarkMapParallel100(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sem := make(chan struct{}, 100)
		var wg sync.WaitGroup
		for j := range srcRows {
			wg.Add(1)
			sem <- struct{}{}
			go func(j int) {
				defer wg.Done()
				outRows[j] = convert(srcRows[j])
				<-sem
			}(j)
		}
		wg.Wait()
	}
}

// wait 模拟一次 100µs 的远程调用：这段循环里 100% 的时间都在“等”。
func wait() { time.Sleep(100 * time.Microsecond) }

func BenchmarkWaitSerial(b *testing.B) {
	for i := 0; i < b.N; i++ {
		for j := 0; j < 200; j++ {
			wait()
		}
	}
}

func BenchmarkWaitParallel100(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sem := make(chan struct{}, 100)
		var wg sync.WaitGroup
		for j := 0; j < 200; j++ {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				wait()
				<-sem
			}()
		}
		wg.Wait()
	}
}

// paddedShard128 按 128 字节对齐（Apple M1 的缓存行是 128 字节）。
type paddedShard128 struct {
	mu sync.Mutex
	n  int64
	_  [104]byte
}

type Padded128Counter struct {
	s    [shards]paddedShard128
	next atomic.Uint64
}

func (c *Padded128Counter) Shard() int { return int((c.next.Add(1) - 1) % shards) }

func (c *Padded128Counter) Inc(s int) {
	c.s[s].mu.Lock()
	c.s[s].n++
	c.s[s].mu.Unlock()
}

func BenchmarkCounterSharded128(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		s := pc128.Shard()
		for pb.Next() {
			pc128.Inc(s)
		}
	})
}

var pc128 Padded128Counter
