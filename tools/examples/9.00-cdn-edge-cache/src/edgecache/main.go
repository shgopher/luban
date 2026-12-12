// edgecache —— 原理版：用 40 行把「边缘缓存」的核心语义跑给你看
// 它模拟 nginx proxy_cache 的三件事：按缓存键存副本、TTL 内直接返回旧值（固化）、
// 过期才回源拿新值。源站是一个函数，返回"当前版本"。
//
// 运行：go run main.go
package main

import (
	"fmt"
	"time"
)

type entry struct {
	body      string
	expiresAt time.Time // TTL 到期时刻
}

func main() {
	cache := map[string]entry{}      // 边缘缓存：键 → 副本
	originVersion := "v1"            // 源站当前内容版本（可被"发布"改掉）
	fetchOrigin := 0                 // 回源次数

	// request 模拟一个用户请求打到边缘节点
	request := func(url string) string {
		e, ok := cache[url]
		if ok && time.Now().Before(e.expiresAt) {
			return "HIT      " + e.body // TTL 没到：直接回旧值，不问源站
		}
		fetchOrigin++ // 没副本或已过期：回源
		body := "url=" + url + " content=" + originVersion
		cache[url] = entry{body: body, expiresAt: time.Now().Add(10 * time.Second)}
		if ok {
			return "EXPIRED  " + body // 有副本但过期：回源后覆盖
		}
		return "MISS     " + body
	}

	// 第一阶段：同一 URL 请求三次，只有第一次回源
	fmt.Println(request("/banner.html")) // MISS
	fmt.Println(request("/banner.html")) // HIT
	fmt.Println(request("/banner.html")) // HIT
	fmt.Println("回源次数:", fetchOrigin) // 1 —— 后两次没碰源站

	// 第二阶段：源站发布 v2，边缘在 TTL 内仍然返回 v1（固化旧值）
	originVersion = "v2"
	fmt.Println(request("/banner.html")) // HIT  —— 还是 v1，源站改了也白改

	// 第三阶段：等 TTL 过期，下一次请求才看到 v2
	time.Sleep(11 * time.Second)
	fmt.Println(request("/banner.html")) // EXPIRED —— 这一次才回源
	fmt.Println("回源次数:", fetchOrigin) // 2
}
