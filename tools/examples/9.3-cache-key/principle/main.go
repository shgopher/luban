package main

import (
	"fmt"
	"sort"
	"strings"
)

// req 是一次请求。url 是完整地址，encoding 是客户端声明的压缩能力。
type req struct {
	url      string
	encoding string
}

const base = "https://cdn.example.com/static/app.js"

// dropNoise 丢掉不改变响应体的参数；dropVersion 再额外丢掉 v。
func normalize(raw string, dropVersion bool) string {
	parts := strings.SplitN(raw, "?", 2)
	path := parts[0]
	if len(parts) == 1 {
		return path
	}
	kept := make([]string, 0, 4)
	for _, pair := range strings.Split(parts[1], "&") {
		k := strings.SplitN(pair, "=", 2)[0]
		if k == "utm_source" || k == "utm_medium" || k == "spm" || k == "from" || k == "_t" {
			continue
		}
		if dropVersion && k == "v" {
			continue
		}
		kept = append(kept, pair)
	}
	sort.Strings(kept) // 参数顺序不影响内容，排序后落到同一把键
	if len(kept) == 0 {
		return path
	}
	return path + "?" + strings.Join(kept, "&")
}

// simulate 用一把键函数跑一组请求，返回键数、命中数、拿错内容的次数。
func simulate(reqs []req, key func(req) string, body func(req) string) (int, int, int) {
	cache := make(map[string]string)
	seen := make(map[string]bool)
	hit, wrong := 0, 0
	for _, r := range reqs {
		k := key(r)
		seen[k] = true
		if old, ok := cache[k]; ok {
			hit++
			if old != body(r) {
				wrong++
			}
			continue
		}
		cache[k] = body(r)
	}
	return len(seen), hit, wrong
}

func report(label string, reqs []req, key func(req) string, body func(req) string) {
	keys, hit, wrong := simulate(reqs, key, body)
	fmt.Printf("%-12s keys=%-3d HIT=%-3d/100 hit=%5.1f%% wrong=%d\n",
		label, keys, hit, float64(hit)/float64(len(reqs))*100, wrong)
}

func main() {
	// 第一组：同一份 app.js，前端挂了五种链接，每种各来 20 次。
	var campaign []req
	for _, u := range []string{
		base,
		base + "?utm_source=wechat",
		base + "?utm_source=xhs&utm_medium=post",
		base + "?b=2&a=1",
		base + "?a=1&b=2",
	} {
		for i := 0; i < 20; i++ {
			campaign = append(campaign, req{url: u})
		}
	}
	sameBody := func(req) string { return "app-v1" }
	fmt.Println("== 一组 100 次请求：同一份 app.js，五种链接 ==")
	report("整串URL入键", campaign, func(r req) string { return r.url }, sameBody)
	report("规范化后入键", campaign, func(r req) string { return normalize(r.url, false) }, sameBody)

	// 第二组：50 次 v=1，跟着 50 次 v=2，源站按 v 返回不同文件。
	var versions []req
	for i := 0; i < 50; i++ {
		versions = append(versions, req{url: base + "?v=1"})
	}
	for i := 0; i < 50; i++ {
		versions = append(versions, req{url: base + "?v=2"})
	}
	versionBody := func(r req) string {
		if strings.Contains(r.url, "v=2") {
			return "body=v2"
		}
		return "body=v1"
	}
	fmt.Println("\n== 键少一个维度：v=1 先到，v=2 后到 ==")
	report("丢掉v", versions, func(r req) string { return normalize(r.url, true) }, versionBody)
	report("保留v", versions, func(r req) string { return normalize(r.url, false) }, versionBody)

	// 第三组：同一 URL，50 次 gzip、50 次 br，源站按能力返回不同字节。
	var encodings []req
	for i := 0; i < 50; i++ {
		encodings = append(encodings, req{url: base, encoding: "gzip"})
	}
	for i := 0; i < 50; i++ {
		encodings = append(encodings, req{url: base, encoding: "br"})
	}
	encBody := func(r req) string { return "enc=" + r.encoding }
	fmt.Println("\n== 键少请求头：同一 URL，gzip 与 br 各 50 次 ==")
	report("编码不入键", encodings, func(r req) string { return normalize(r.url, false) }, encBody)
	report("编码入键", encodings, func(r req) string {
		return normalize(r.url, false) + "|" + r.encoding
	}, encBody)

	// 维度乘法：每多一个维度，键空间乘一次取值数。
	fmt.Println("\n== 维度乘法：每个维度 3 个取值，总 QPS 固定 100000 ==")
	keys := 1
	for _, dim := range []string{"query", "编码", "语言", "租户"} {
		keys *= 3
		fmt.Printf("加到 %-4s：%4d 把键，每把键 %.0f QPS\n", dim, keys, 100000.0/float64(keys))
	}
}
