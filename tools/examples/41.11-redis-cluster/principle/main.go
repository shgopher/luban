// 41.11 原理版：不装 Redis，在内存里搭一个「3 节点 + 16384 槽」的假集群，
// 让三种客户端（不认重定向 / 跟 ASK 但不发 ASKING / 完整实现）走同一段迁移过程。
// 跑法： go run ./principle
package main

import "fmt"

// crc16 是 Redis 算槽用的校验函数（CRC16-XMODEM：多项式 0x1021，初值 0）。
func crc16(s string) int {
	x := 0
	for i := 0; i < len(s); i++ {
		x ^= int(s[i]) << 8
		for b := 0; b < 8; b++ {
			if x&0x8000 != 0 {
				x = (x << 1) ^ 0x1021
			} else {
				x <<= 1
			}
			x &= 0xffff
		}
	}
	return x
}

func slotOf(key string) int { return crc16(key) % 16384 } // 槽号 = 16 位校验值对 16384 取余

// 假节点：只保留演示要用的三样状态。
type node struct {
	name    string
	data    map[string]string
	migrate int  // 正在迁出的槽号，-1 表示没有
	imp     bool // 本节点是否正在导入这个槽
}

type reply struct {
	val   string
	moved *node // 非 nil：回话是 MOVED，指向真正的属主
	ask   *node // 非 nil：回话是 ASK，指向临时目的地
}

var owner = map[int]*node{} // 槽号 → 属主节点，三个节点共用这张表
var tar *node               // 迁移目标

func (n *node) handle(key string, asking bool) reply {
	s := slotOf(key)
	if owner[s] == n {
		if v, ok := n.data[key]; ok {
			return reply{val: v}
		}
		if n.migrate == s { // 槽在迁出，且这个 key 已经搬走了
			return reply{ask: tar}
		}
		return reply{val: "(nil)"}
	}
	if n.imp && asking { // 导入中且带了 ASKING：这次放行
		return reply{val: n.data[key]}
	}
	return reply{moved: owner[s]} // 其余情况都回 MOVED，指向真正的属主
}

// 客户端：cache 就是「本地槽缓存」；三种客户端的差别只在遇到 ASK/MOVED 时怎么办。
type client struct {
	name   string
	follow bool // 收到重定向后是否改发目标节点
	asking bool // 发往导入中的节点时，是否先发 ASKING
	cache  map[int]*node
	hops   int // 一共发了几次请求
}

func (c *client) send(n *node, key string, asking bool) reply {
	c.hops++
	return n.handle(key, asking)
}

func (c *client) get(key string) string {
	s := slotOf(key)
	cur := c.cache[s]
	if cur == nil {
		cur = owner[s] // 缓存没有就问一次「谁管这个槽」——真实客户端启动时也是这样
	}
	for hop := 1; hop <= 8; hop++ {
		r := c.send(cur, key, false)
		if r.val != "" {
			return r.val
		}
		if r.ask != nil {
			if !c.follow {
				return "err: 不认识 ASK（把错误甩给调用方）"
			}
			if c.asking { // 先发 ASKING 放行，再发真正的命令
				if v := c.send(r.ask, key, true); v.val != "" {
					return v.val
				}
				return "err: ASKING 后仍未取到"
			}
			cur = r.ask // 跟过去但没带 ASKING：目标节点会把我们送回属主，来回打转
			continue
		}
		if !c.follow {
			return fmt.Sprintf("err: MOVED %d %s", s, r.moved.name)
		}
		c.cache[s] = r.moved // 槽永久换主人：更新缓存，下次直接去新节点
		cur = r.moved
	}
	return "err: 打转 8 跳仍未取到"
}

func main() {
	a := &node{name: "A", data: map[string]string{}, migrate: -1}
	b := &node{name: "B", data: map[string]string{}, migrate: -1}
	c := &node{name: "C", data: map[string]string{}, migrate: -1}
	for s := 0; s < 16384; s++ {
		switch {
		case s <= 5460:
			owner[s] = a
		case s <= 10922:
			owner[s] = b
		default:
			owner[s] = c
		}
	}
	tar = b

	s := slotOf("foo")
	fmt.Printf("1) slot(\"foo\") = crc16(\"foo\") %% 16384 = %d，属主 %s\n", s, owner[s].name)
	owner[s].data["foo"] = "v1"

	// 客户端把请求发给了错节点：A 回 MOVED，客户端改发 C，并记住新地址。
	wrong := &client{name: "完整实现", follow: true, asking: true, cache: map[int]*node{s: a}}
	fmt.Printf("2) 错发到 A：GET foo → 结果=%q 请求次数=%d\n", wrong.get("foo"), wrong.hops)
	before := wrong.hops
	fmt.Printf("   同一客户端再 GET 一次（缓存已更新）→ 结果=%q 请求次数=%d\n\n", wrong.get("foo"), wrong.hops-before)

	// 迁移开始：先把 key 搬到 B，槽 12182 的归属还写在 C 名下。
	owner[s].migrate = s
	b.imp = true
	delete(owner[s].data, "foo")
	b.data["foo"] = "v1"
	fmt.Printf("3) MIGRATE 把 foo 搬到 B；槽 %d 仍归 C——这就是 ASK 存在的理由\n", s)
	for _, cc := range []*client{
		{name: "不认重定向", follow: false, cache: map[int]*node{}},
		{name: "跟 ASK 不发 ASKING", follow: true, asking: false, cache: map[int]*node{}},
		{name: "完整实现", follow: true, asking: true, cache: map[int]*node{}},
	} {
		fmt.Printf("   GET foo 用「%s」→ %-26q 请求次数=%d\n", cc.name, cc.get("foo"), cc.hops)
	}

	// 迁移收尾：SETSLOT 12182 NODE B，槽正式换主人。
	owner[s] = b
	c.migrate = -1
	b.imp = false
	fmt.Printf("\n4) SETSLOT %d NODE B：槽正式归 B，C 从此只会回 MOVED\n", s)
	for _, cc := range []*client{
		{name: "缓存里还是 C", follow: true, asking: true, cache: map[int]*node{s: c}},
		{name: "不认重定向", follow: false, cache: map[int]*node{s: c}},
	} {
		fmt.Printf("   GET foo 用「%s」→ %-16q 请求次数=%d\n", cc.name, cc.get("foo"), cc.hops)
	}
}
