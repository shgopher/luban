// 34.7 多级分流：把「入口 100 万 QPS，最后有多少落到下游」算成一条漏斗。
//
// 为什么要把「静态回源」和「DB 读」分开记：它们是两个不同的下游，
// 一个是 Nginx 的磁盘、一个是数据库的连接池。合并成一个数字只方便做容量估算，
// 不能当成同一个队列去看排队论。
package main

import (
	"fmt"
	"math"
	"strings"
)

const (
	entryQPS    = 1_000_000 // 入口总 QPS（用户发出的全部请求）
	staticShare = 0.70      // 其中静态资源占比：图片 / CSS / JS / 字体
)

// 三个命中率就是三行「假设」：改它，结论会变，但漏斗的形状不会变。
type hits struct {
	client float64 // 客户端缓存命中率（只对静态资源有效）
	cdn    float64 // CDN 命中率（只对活着到达 CDN 的静态资源有效）
	server float64 // 服务端缓存命中率（只对动态读有效）
}

type funnel struct {
	clientBlocked int64 // 被浏览器本地缓存挡掉，没出网卡
	cdnBlocked    int64 // 被 CDN 边缘挡掉，没回你的机房
	originStatic  int64 // 回源到源站的静态请求：占用 Nginx / 带宽，不查 DB
	serverBlocked int64 // 被服务端缓存挡掉，没查 DB
	dbRead        int64 // 真正打到 DB 的读
}

// round 是必须的：1e6*0.7 在浮点里是 700000.0000000001，直接截断会少 1，
// 打印出来变成 73999，读者会以为代码算错了。
func round(x float64) int64 { return int64(math.Round(x)) }

func run(h hits) funnel {
	static := float64(entryQPS) * staticShare
	dyn := float64(entryQPS) * (1 - staticShare)

	clientBlocked := static * h.client
	toCDN := static - clientBlocked // 客户端缓存没挡住，请求真的发出来了
	cdnBlocked := toCDN * h.cdn
	originStatic := toCDN - cdnBlocked // CDN 也没挡住，回源

	serverBlocked := dyn * h.server
	dbRead := dyn - serverBlocked

	return funnel{
		clientBlocked: round(clientBlocked),
		cdnBlocked:    round(cdnBlocked),
		originStatic:  round(originStatic),
		serverBlocked: round(serverBlocked),
		dbRead:        round(dbRead),
	}
}

// downstream 是「到源站出口的总量」：静态回源 + DB 读。
func (f funnel) downstream() int64 { return f.originStatic + f.dbRead }

// 中文按两格宽算，否则 %-18s 会把表格排歪。
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 0x2E7F {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func padLeft(s string, n int) string {
	if d := n - displayWidth(s); d > 0 {
		return strings.Repeat(" ", d) + s
	}
	return s
}

func padRight(s string, n int) string {
	if d := n - displayWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// comma 给数字加千分位，让 100 万和 7.4 万一眼能分开。
func comma(v int64) string {
	s := fmt.Sprintf("%d", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func main() {
	normal := run(hits{client: 0.60, cdn: 0.95, server: 0.80})

	fmt.Printf("入口 %s QPS ＝ 静态 %s 万 + 动态 %s 万\n\n",
		comma(entryQPS),
		strings.TrimSuffix(fmt.Sprintf("%.0f", float64(entryQPS)*staticShare/1e4), ".0"),
		strings.TrimSuffix(fmt.Sprintf("%.0f", float64(entryQPS)*(1-staticShare)/1e4), ".0"))

	// 静态和动态是两条独立的线：静态再怎么挡，一次都不会查 DB。
	// 把它们画成一条线，是初学者最常见的一个误解。
	fmt.Println("静态线（70 万）：浏览器本地缓存 → CDN 边缘 → 源站磁盘")
	// 注意这里减的是「静态线的总量」，不是入口总量：
	// 客户端缓存只挡静态资源，动态那 30 万一个都没被它挡住。
	staticQPS := round(float64(entryQPS) * staticShare)
	fmt.Printf("  70 万 → 客户端缓存挡 %s → 剩 %s（这 %s 是真的发出去了）\n",
		padLeft(comma(normal.clientBlocked), 8), padLeft(comma(staticQPS-normal.clientBlocked), 8), "28 万")
	fmt.Printf("       → CDN 挡 %s → 剩 %s（回源出口，不查 DB）\n",
		padLeft(comma(normal.cdnBlocked), 8), padLeft(comma(normal.originStatic), 8))
	fmt.Println("动态线（30 万）：服务端缓存 → 数据库")
	fmt.Printf("  30 万 → 服务端缓存挡 %s → 剩 %s（DB 出口）\n\n",
		padLeft(comma(normal.serverBlocked), 8), padLeft(comma(normal.dbRead), 8))
	fmt.Printf("下游总出口（静态回源 %s + DB 读 %s）＝ %s QPS ＝ 入口的 %.1f%%\n\n",
		comma(normal.originStatic), comma(normal.dbRead), comma(normal.downstream()),
		float64(normal.downstream())/float64(entryQPS)*100)

	fmt.Println("某一级挂了，同一套容量要面对多少：")
	for _, sc := range []struct {
		name string
		h    hits
	}{
		{"正常", hits{0.60, 0.95, 0.80}},
		{"客户端缓存全失效", hits{0, 0.95, 0.80}},
		{"CDN 全部回源", hits{0.60, 0, 0.80}},
		{"服务端缓存全失效", hits{0.60, 0.95, 0}},
		{"三级全失效", hits{0, 0, 0}},
	} {
		f := run(sc.h)
		fmt.Printf("  %s 下游 %s QPS（静态回源 %s / DB %s）＝ 正常的 %.1f 倍\n",
			padRight(sc.name, 20),
			padLeft(comma(f.downstream()), 8),
			comma(f.originStatic), comma(f.dbRead),
			float64(f.downstream())/float64(normal.downstream()))
	}
}
