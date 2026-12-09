// 原理层演示：不用任何 SDK，只用 W3C traceparent 手动 inject/extract。
// 目的：把“链路断在哪一跳”变成可观察的数字，而不是一句“上下文要传播”。
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
)

// SpanContext 是跨进程传递的最小集合：只有这四个字段必须过去。
type SpanContext struct {
	TraceID string // 32 hex
	SpanID  string // 16 hex
	Sampled bool
}

var tpRe = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-(0[01])$`)

// record 收集每次调用，最后按 trace_id 分组看树是不是完整的。
var record []string

// 每个服务自己生成的 span id：真实 SDK 用随机数，这里用计数器保证可复现。
var spanSeq int

func newSpanID() string {
	spanSeq++
	return fmt.Sprintf("%016x", spanSeq)
}

func inject(sc SpanContext, h http.Header) {
	flag := "00"
	if sc.Sampled {
		flag = "01"
	}
	h.Set("traceparent", fmt.Sprintf("00-%s-%s-%s", sc.TraceID, sc.SpanID, flag))
}

func extract(h http.Header) (SpanContext, bool) {
	m := tpRe.FindStringSubmatch(h.Get("traceparent"))
	if m == nil {
		return SpanContext{}, false
	}
	return SpanContext{TraceID: m[1], SpanID: m[2], Sampled: m[3] == "01"}, true
}

// service 模拟一个服务的入口与出口：
// 入口 extract，出口 inject。injectOut=false 用来模拟“网关把 header 吞了”。
func service(name string, downstream string, hop *httptest.Server, injectOut bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		incoming, ok := extract(r.Header)
		if !ok {
			// 断链：下游只能起一条新 trace（真实 SDK 里就是一个新 trace_id）
			id := fmt.Sprintf("deadbeef%024x", len(record)+1) // 断链时新起的 trace
			incoming = SpanContext{TraceID: id, Sampled: true}
			record = append(record, fmt.Sprintf("[断链] %-9s 没收到 traceparent，新起 trace %s", name, incoming.TraceID[:8]))
		}
		me := SpanContext{TraceID: incoming.TraceID, SpanID: newSpanID(), Sampled: incoming.Sampled}
		record = append(record, fmt.Sprintf("span   %-9s trace=%s id=%s parent=%s", name, me.TraceID[:8], short(me.SpanID), short(incoming.SpanID)))
		if downstream == "" {
			return
		}
		req, _ := http.NewRequest(http.MethodGet, hop.URL, nil)
		if injectOut {
			inject(me, req.Header) // 关键：把“我”这个 span 作为下一跳的 parent 注入
		}
		if _, err := http.DefaultClient.Do(req); err != nil {
			http.Error(w, err.Error(), 502)
		}
	}
}

func short(s string) string {
	if len(s) < 8 {
		return "-"
	}
	return s[len(s)-8:]
}

func main() {
	inv := httptest.NewServer(service("inventory", "", nil, true))
	defer inv.Close()
	order := httptest.NewServer(service("order", "inventory", inv, true))
	defer order.Close()
	gw := httptest.NewServer(service("gateway", "order", order, true))
	defer gw.Close()

	root := SpanContext{
		TraceID: "4bf92f3577b34da6a3ce929d0e0e4736",
		SpanID:  "00f067aa0ba902b7",
		Sampled: true,
	}

	run := func(label string, srv *httptest.Server, withHeader bool) {
		record = nil
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		if withHeader {
			inject(root, req.Header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			panic(err)
		}
		resp.Body.Close()
		fmt.Println(label)
		for _, r := range record {
			fmt.Println("  " + r)
		}
		fmt.Printf("  => %d 条 span，%d 棵 trace\n\n", len(record), treeCount())
	}

	// A：每一跳都注入 —— 1 棵树、3 个 span
	run("A 三跳都注入 traceparent：", gw, true)

	// B：gateway 把 header 吞了 —— 断成 1 + 2 两棵树
	gwBroken := httptest.NewServer(service("gateway", "order", order, false))
	defer gwBroken.Close()
	run("B gateway 忘记注入（模拟网关剥离 header）：", gwBroken, true)
}

var traceIDRe = regexp.MustCompile(`trace=([0-9a-f]{8})`)

func treeCount() int {
	seen := map[string]bool{}
	for _, r := range record {
		if m := traceIDRe.FindStringSubmatch(r); m != nil {
			seen[m[1]] = true
		}
	}
	return len(seen)
}
