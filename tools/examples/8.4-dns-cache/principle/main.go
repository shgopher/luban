package main

import "fmt"

type entry struct {
	ip       string
	ttl, exp int64 // 生存时间、到期时刻（虚拟时钟，单位秒）
}

var (
	now    int64
	authIP = "203.0.113.10"
	cache  = map[string]entry{}
)

func authority(name string) entry {
	if name == "www.luban.test." {
		return entry{authIP, 30, now + 30}
	}
	return entry{"NXDOMAIN", 15, now + 15}
}

func resolve(name string) (string, int64, string) {
	if e, ok := cache[name]; ok && now < e.exp {
		return e.ip, e.exp - now, "cache"
	}
	e := authority(name)
	cache[name] = e
	return e.ip, e.ttl, "authority"
}

func show(label, key, name string) {
	ip, ttl, from := resolve(name)
	fmt.Printf("%s %-7s ip=%-13s ttl=%2d from=%s\n", label, key, ip, ttl, from)
}

func main() {
	show("t=0 ", "www", "www.luban.test.")
	now, authIP = 5, "203.0.113.20"
	show("t=5 ", "www", "www.luban.test.")
	now = 30
	show("t=30", "www", "www.luban.test.")
	now = 6
	show("t=6 ", "missing", "missing.luban.test.")
	now = 20
	show("t=20", "missing", "missing.luban.test.")
}
