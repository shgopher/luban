// 原理版：不依赖 gRPC，只有函数链和整数算术。
// 用来看清两件事：拦截器为什么“第一个注册在最外层”，窗口为什么能把积压钉死。
package main

import "fmt"

type Handler func(req string) (string, error)
type Interceptor func(Handler) Handler

func auth(next Handler) Handler {
	return func(r string) (string, error) {
		fmt.Println("  auth     进入")
		defer fmt.Println("  auth     退出")
		if r == "" {
			return "", fmt.Errorf("未认证")
		}
		return next(r)
	}
}

func metrics(next Handler) Handler {
	return func(r string) (string, error) {
		fmt.Println("  metrics  进入")
		defer fmt.Println("  metrics  退出")
		res, err := next(r)
		return res, err
	}
}

func chain(h Handler, is ...Interceptor) Handler {
	for i := len(is) - 1; i >= 0; i-- { // 逆序包裹：第一个注册的在最外层
		h = is[i](h)
	}
	return h
}

const (
	producePerTick = 10 // 每毫秒生产 10 条 = 10,000 条/秒
	consumePerTick = 3  // 每毫秒消费 3 条 = 3,000 条/秒
	ticks          = 5000
	window         = 100 // 流控窗口：允许未确认的最大条数
)

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	fmt.Println("=== 拦截器链（注册顺序：auth → metrics → handler）===")
	h := chain(func(r string) (string, error) {
		fmt.Printf("  handler  处理 %q\n", r)
		return "ok", nil
	}, auth, metrics)
	if _, err := h("q=1"); err != nil {
		fmt.Println("err:", err)
	}

	fmt.Println("\n=== 无流控：发送方想发多少发多少 ===")
	inflight, maxIn, produced := 0, 0, 0
	for t := 0; t < ticks; t++ {
		inflight += producePerTick
		produced += producePerTick
		inflight -= min(consumePerTick, inflight)
		if inflight > maxIn {
			maxIn = inflight
		}
	}
	fmt.Printf("5 秒内生产 %d 条，消费 %d 条，积压 %d 条（最大在途 %d）\n",
		produced, produced-inflight, inflight, maxIn)
	fmt.Printf("按每条 1KB 估算：接收端要缓存 %.1f MB —— 这就是 OOM 的来源\n", float64(maxIn)/1024)

	fmt.Printf("\n=== 有流控：窗口 %d ===\n", window)
	inflight, maxIn, produced, consumed := 0, 0, 0, 0
	for t := 0; t < ticks; t++ {
		send := min(producePerTick, window-inflight) // 窗口满了就阻塞（背压）
		inflight += send
		produced += send
		c := min(consumePerTick, inflight)
		inflight -= c
		consumed += c
		if inflight > maxIn {
			maxIn = inflight
		}
	}
	fmt.Printf("5 秒内实际发送 %d 条，消费 %d 条，积压 %d 条（最大在途 %d）\n",
		produced, consumed, inflight, maxIn)
	fmt.Printf("发送方被阻塞：把 50000 条推完需要 %.1f 秒（吞吐被消费者限制）\n",
		float64(50000)/float64(consumePerTick*1000))
}
