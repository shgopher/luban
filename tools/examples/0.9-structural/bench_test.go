package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sync"
	"testing"
)

// ---------- 装饰器：层数与成本 ----------

func benchChain(n int) http.Handler {
	mws := make([]Middleware, n)
	for i := range mws {
		mws[i] = WithNoop
	}
	return Chain(okHandler, mws...)
}

func BenchmarkChain(b *testing.B) {
	for _, n := range []int{0, 3, 10, 15, 20, 22, 23, 24, 30, 40} {
		b.Run(fmt.Sprintf("layers=%d", n), func(b *testing.B) {
			h := benchChain(n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				h.ServeHTTP(nopWriter{}, req)
			}
		})
	}
}

// ---------- 适配器：三种写法的成本 ----------

var adapterBytes = []byte("alpha,beta,gamma")

func BenchmarkAdapterWriterFunc(b *testing.B) {
	n := 0
	w := writerFunc(func(p []byte) (int, error) { n += len(p); return len(p), nil })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = w.Write(adapterBytes)
	}
	_ = n
}

func BenchmarkAdapterJoin(b *testing.B) {
	var sb bytesWriter
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = (joinAdapter{&sb}).Write(adapterBytes)
	}
}

func BenchmarkAdapterSliceReader(b *testing.B) {
	var parts = []string{"alpha,", "beta,", "gamma"}
	r := &sliceReader{}
	buf := make([]byte, 32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.parts = parts
		r.buf = r.buf[:0]
		for {
			if _, err := r.Read(buf); err == io.EOF {
				break
			}
		}
	}
}

// bytesWriter 不分配、不做任何事，只用于让 joinAdapter 的分配全部记在自己头上。
type bytesWriter struct{ n int }

func (w *bytesWriter) Write(p []byte) (int, error) { w.n += len(p); return len(p), nil }

// ---------- 代理：命中与未命中 ----------

func BenchmarkProxyCacheHit(b *testing.B) {
	p := newCachingProxy(&staticSource{m: map[string]string{"k": "v"}})
	ctx := context.Background()
	if _, err := p.Get(ctx, "k"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = p.Get(ctx, "k")
	}
}

func BenchmarkProxyNoProxy(b *testing.B) {
	s := &staticSource{m: map[string]string{"k": "v"}}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.Get(ctx, "k")
	}
}

// ---------- 享元：共享与不共享 ----------

func BenchmarkFlyweightGet(b *testing.B) {
	f := newGlyphFactory()
	g := f.get('a')
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g = f.get('a')
	}
	_ = g
}

func BenchmarkFlyweightDirect(b *testing.B) {
	var g *glyph
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g = &glyph{ch: 'a', font: "NotoSans"}
	}
	_ = g
}

// ---------- 池化：值 / 指针 / 不池化 ----------

var byteSink []byte

func BenchmarkMakeBytes(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		byteSink = make([]byte, 0, 4096)
	}
	_ = byteSink
}

var poolValue = sync.Pool{New: func() any { return make([]byte, 0, 4096) }}

func BenchmarkPoolBytesValue(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v := poolValue.Get().([]byte)
		poolValue.Put(v[:0])
	}
}

var poolPtr = sync.Pool{New: func() any { return new([]byte) }}

func BenchmarkPoolBytesPtr(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p := poolPtr.Get().(*[]byte)
		*p = (*p)[:0]
		poolPtr.Put(p)
	}
}

// ---------- 对照：纯函数嵌套，不经过 http.Handler ----------

func nestedFunc(n int) func() {
	f := func() {}
	for i := 0; i < n; i++ {
		next := f
		f = func() { next() }
	}
	return f
}

func BenchmarkNestedFunc(b *testing.B) {
	for _, n := range []int{10, 20, 23, 24, 30, 40} {
		b.Run(fmt.Sprintf("layers=%d", n), func(b *testing.B) {
			f := nestedFunc(n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				f()
			}
		})
	}
}

// ---------- 对照：把每层栈帧放大到 1 KB，看台阶会不会移动 ----------

func withFrame1KB(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf [1024]byte
		buf[0] = 1
		next.ServeHTTP(w, r)
		runtime.KeepAlive(&buf)
	})
}

func BenchmarkChain1KB(b *testing.B) {
	for _, n := range []int{20, 22, 23, 24, 30} {
		b.Run(fmt.Sprintf("layers=%d", n), func(b *testing.B) {
			mws := make([]Middleware, n)
			for i := range mws {
				mws[i] = withFrame1KB
			}
			h := Chain(okHandler, mws...)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				h.ServeHTTP(nopWriter{}, req)
			}
		})
	}
}

// ---------- 组合：接口树 vs 具体类型树 ----------

type concreteFile struct{ size int }

type concreteDir struct {
	files []concreteFile
	dirs  []*concreteDir
}

func (d *concreteDir) size() int {
	t := 0
	for _, f := range d.files {
		t += f.size
	}
	for _, sd := range d.dirs {
		t += sd.size()
	}
	return t
}

func buildTrees() (Node, *concreteDir) {
	root := &dir{name: "/"}
	croot := &concreteDir{}
	for i := 0; i < 100; i++ {
		d := &dir{name: "d"}
		cd := &concreteDir{}
		for j := 0; j < 100; j++ {
			d.Add(&file{name: "f", size: 1})
			cd.files = append(cd.files, concreteFile{size: 1})
		}
		root.Add(d)
		croot.dirs = append(croot.dirs, cd)
	}
	return root, croot
}

func BenchmarkCompositeInterface(b *testing.B) {
	root, _ := buildTrees()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if root.Size() != 10000 {
			b.Fatal("wrong size")
		}
	}
}

func BenchmarkCompositeConcrete(b *testing.B) {
	_, croot := buildTrees()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if croot.size() != 10000 {
			b.Fatal("wrong size")
		}
	}
}
