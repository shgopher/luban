package main

import "fmt"

type item struct {
	body   string
	expire int
}

type edge struct {
	cache map[string]item
	now   int
	pulls int
}

func (e *edge) get(url, body string, ttl int) string {
	if it, ok := e.cache[url]; ok && e.now < it.expire {
		return "HIT " + it.body
	}
	e.pulls++
	e.cache[url] = item{body: body, expire: e.now + ttl}
	return "MISS " + body
}

func (e *edge) warm(url, body string, ttl int) string {
	return e.get(url, body, ttl)
}

func (e *edge) purge(url string) { delete(e.cache, url) }
func (e *edge) tick(n int)       { e.now += n }

func main() {
	newURL, sameURL := "/app.9f2c.js", "/app.js"

	a := &edge{cache: map[string]item{}}
	fmt.Println("A 先预热后切源：", a.warm(sameURL, "v1", 5), "→ 源站改成 v2 后用户拿到", a.get(sameURL, "v2", 5), "回源", a.pulls)

	b := &edge{cache: map[string]item{}}
	fmt.Println("B 先切源后预热：", b.warm(sameURL, "v2", 5))
	fmt.Println("  两个用户：    ", b.get(sameURL, "v2", 5), b.get(sameURL, "v2", 5), "回源", b.pulls)

	c := &edge{cache: map[string]item{}}
	keys := []string{"/a.js", "/b.js", "/c.js"}
	for _, u := range keys {
		c.warm(u, "v1", 5)
	}
	for _, u := range keys {
		c.purge(u)
	}
	fmt.Print("C 全站刷新后三人： ")
	for _, u := range keys {
		fmt.Print(c.get(u, "v2", 5), " ")
	}
	fmt.Println("← 三把键各回源一次，回源", c.pulls)

	d := &edge{cache: map[string]item{}}
	d.warm(newURL, "v2", 5)
	d.get(newURL, "v2", 5)
	d.tick(6)
	fmt.Println("D 版本化+TTL到期：", d.get(newURL, "v2", 5), "回源", d.pulls)
}
