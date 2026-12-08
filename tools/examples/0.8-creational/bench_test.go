package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---------- 单例：初始化完成后的读路径 ----------

var readSink *client

func BenchmarkReadOnce(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		readOnce.Do(func() {})
		readSink = readOnceV
	}
}

func BenchmarkReadMutex(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		readMu.RLock()
		readSink = readPlain
		readMu.RUnlock()
	}
}

func BenchmarkReadAtomic(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		readSink = readAtomic.Load()
	}
}

// ---------- 工厂：内联（结果不逃逸） vs 逃逸 ----------

var (
	storeSink          Store
	concreteSink       *memStore
	storeSinkInt       int
	concreteSinkInt    int
	newStoreConcreteFn = NewStoreConcrete
)

func BenchmarkNewStoreLocal(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s := NewStore("mem")
		if v, ok := s.Get("a"); ok {
			storeSinkInt = len(v) // 只把长度写出去，实例本身不逃逸
		}
	}
}

func BenchmarkNewStoreConcreteLocal(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s := NewStoreConcrete()
		if v, ok := s.Get("a"); ok {
			concreteSinkInt = len(v)
		}
	}
}

func BenchmarkNewStoreEscape(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		storeSink = NewStore("mem")
	}
}

func BenchmarkNewStoreConcreteEscape(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		concreteSink = NewStoreConcrete()
	}
}

// ---------- 建造者：位置参数 / options / 链式 Builder ----------

var (
	clientSink *Client
	optsBase   = []Option{WithTimeout(5 * time.Second), WithRetries(3), WithTLS()}
	optsTags   = []Option{WithTimeout(5 * time.Second), WithRetries(3), WithTLS(), WithTags("blue", "canary")}
)

func BenchmarkNewClientArgs(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		clientSink = NewClientArgs(":8080", 5*time.Second, 3, true)
	}
}

func BenchmarkNewClientOptions(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		clientSink = NewClient(":8080", optsBase...)
	}
}

func BenchmarkNewClientOptionsTags(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		clientSink = NewClient(":8080", optsTags...)
	}
}

func BenchmarkNewClientOptionsHot(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		clientSink = NewClient(":8080",
			WithTimeout(5*time.Second), WithRetries(3), WithTLS(), WithTags("blue", "canary"))
	}
}

func BenchmarkNewBuilder(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		bb := NewBuilder(":8080")
		bb.Timeout(5 * time.Second).Retries(3).TLS()
		c, _ := bb.Build()
		clientSink = c
	}
}

func BenchmarkNewBuilderNoTags(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		bb := NewBuilder(":8080")
		bb.Timeout(5 * time.Second).Retries(3)
		c, _ := bb.Build()
		clientSink = c
	}
}

// ---------- 兜底：确认 atomic 版本确实被用到，避免编译器整体删掉 ----------

var _ = atomic.LoadInt32
var _ = sync.Once{}
