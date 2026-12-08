package main

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"
)

func main() {
	fmt.Printf("env: %s %s/%s GOMAXPROCS=%d\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))

	demoDecorator()
	demoAdapter()
	demoProxy()
	demoFacade()
	demoComposite()
	demoPipeline()
	demoBridge()
	demoFlyweight()
}

func demoDecorator() {
	fmt.Println("① 装饰器：接口不变，行为一层层叠上去")
	c := &counter{}
	h := Chain(okHandler, WithCount(c), WithNoop)
	for i := 0; i < 3; i++ {
		h.ServeHTTP(nopWriter{}, req)
	}
	fmt.Printf("   3 次请求后计数=%d\n", c.n)

	var t1, t2 []string
	Chain(okHandler, Tag("auth", &t1), Tag("log", &t1)).ServeHTTP(nopWriter{}, req)
	Chain(okHandler, Tag("log", &t2), Tag("auth", &t2)).ServeHTTP(nopWriter{}, req)
	fmt.Printf("   Chain(auth,log)=%v\n", t1)
	fmt.Printf("   Chain(log,auth)=%v\n\n", t2)
}

func demoAdapter() {
	fmt.Println("② 适配器：接口变了，语义不能变")
	var n int
	cw := writerFunc(func(p []byte) (int, error) { n += len(p); return len(p), nil })
	if _, err := cw.Write([]byte("hello")); err != nil {
		panic(err)
	}
	var sb strings.Builder
	if _, err := (joinAdapter{&sb}).Write([]byte("go")); err != nil {
		panic(err)
	}
	r := &sliceReader{parts: []string{"a,", "b,", "c"}}
	all, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	fmt.Printf("   writerFunc 只转发：写入 %d 字节\n", n)
	fmt.Printf("   joinAdapter 带转换：%q\n", sb.String())
	fmt.Printf("   sliceReader 换接口：%q\n\n", all)
}

func demoProxy() {
	fmt.Println("③ 代理：接口不变，但可以替你说「不」")
	ctx := context.Background()

	bad := &silentCache{
		next: &staticSource{m: map[string]string{"k": "v"}, fail: true},
		m:    map[string]string{},
	}
	v, err := bad.Get(ctx, "k")
	fmt.Printf("   坏代理（吞错）：value=%q err=%v ← 调用方以为成功了\n", v, err)

	down := &staticSource{m: map[string]string{"k": "v"}}
	good := newCachingProxy(down)
	v1, _ := good.Get(ctx, "k")
	v2, _ := good.Get(ctx, "k")
	fmt.Printf("   缓存代理：两次 value=%q/%q，下游调用=%d，缓存命中=%d\n", v1, v2, down.calls, good.hits)

	auth := &authProxy{next: down, user: "guest"}
	_, err = auth.Get(ctx, "k")
	fmt.Printf("   鉴权代理：guest 被拒 err=%v，下游调用仍是 %d 次\n", err, down.calls)

	failDown := &staticSource{m: map[string]string{}, fail: true}
	_, err = newCachingProxy(failDown).Get(ctx, "k")
	fmt.Printf("   好代理遇下游失败：err=%v（原样透传）\n\n", err)
}

func demoFacade() {
	fmt.Println("④ 门面：调用方只调一个方法，不知道后面有五个子系统")
	f := newOrderFacade()
	out, err := f.Place("book", 2)
	if err != nil {
		panic(err)
	}
	fmt.Printf("   成功：%s\n", out)
	if _, err := f.Place("gun", 1); err != nil {
		fmt.Printf("   风控拒绝：%v；库存未动=%d\n\n", err, f.inv.stock["gun"])
	}
}

func demoComposite() {
	fmt.Println("⑤ 组合：容器与叶子实现同一个接口，Size 递归聚合")
	root := demoTree()
	etc := root.children[1]
	fmt.Printf("   %s 总大小 %d 字节（其中 /etc %d）\n\n", root.Name(), root.Size(), etc.Size())
}

func demoPipeline() {
	fmt.Println("⑥ 延伸：管道不是组合，但节点同样只认接口")
	sink := Collect()
	FromSlice([]int{1, 2, 3, 4, 5}).
		Via(Map(func(v any) any { return v.(int) * 10 })).
		Via(Map(func(v any) any { return v.(int) + 1 })).
		To(sink)
	fmt.Printf("   链式管道输出：%v\n", sink.Wait())

	times10 := func(v any) any { return v.(int) * 10 }
	sink2 := Collect()
	FromSlice([]int{1, 2}).Via(Map(times10)).To(sink2)
	fmt.Printf("   同一个算子换个组合复用：%v\n\n", sink2.Wait())
}

func demoBridge() {
	fmt.Println("⑦ 桥接：2 种形状 × 2 种渲染，写成 2 个接口而不是 4 个类型")
	for _, r := range []Renderer{asciiRenderer{}, svgRenderer{}} {
		fmt.Printf("   %s | %s\n", Circle{r: 3, d: r}.Draw(), Rect{w: 4, h: 2, d: r}.Draw())
	}
	fmt.Println()
}

func demoFlyweight() {
	fmt.Println("⑧ 享元：共享不可变的内在状态，位置由调用方自己拿")
	f := newGlyphFactory()
	const n = 100000
	pos := make([]placedGlyph, n)
	for i := 0; i < n; i++ {
		pos[i] = placedGlyph{g: f.get(rune('a' + i%3)), x: i % 1000, y: i / 1000}
	}
	fmt.Printf("   %d 个字符位置，glyph 实例 %d 个，命中 %d 次\n", n, len(f.cache), f.hits)
}
