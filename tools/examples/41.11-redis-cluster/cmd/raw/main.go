// 41.11 生产版实验①：手写 RESP 客户端，把 MOVED / ASK 的每一次来回都打出来。
// 这个客户端不走 go-redis，只为了让你看见「重定向到底长什么样」。
//
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/bin/c411-raw -key=foo
//	-newconn 每条命令新建连接：ASKING 是连接级状态，这样写永远跨不过 ASK
//	-ask=false 收到 ASK 不补 ASKING：目标节点会把请求送回属主，来回打转
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"strings"
	"time"

	"cluster411/internal/slot"
)

type reply struct {
	kind byte   // '+', '-', '$', ':'
	text string // 内容或错误文本
}

type conn struct {
	c  net.Conn
	rd *bufio.Reader
}

var pool = map[string]*conn{}

func getConn(addr string) (*conn, error) {
	if c, ok := pool[addr]; ok {
		return c, nil
	}
	nc, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return nil, err
	}
	c := &conn{c: nc, rd: bufio.NewReader(nc)}
	pool[addr] = c
	return c, nil
}

// 一条命令：发 RESP 数组，收一条回复。
func call(addr string, args ...string) reply {
	c, err := getConn(addr)
	if err != nil {
		return reply{kind: '-', text: "dial: " + err.Error()}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.c.Write([]byte(b.String())); err != nil {
		return reply{kind: '-', text: "write: " + err.Error()}
	}
	head, err := c.rd.ReadString('\n')
	if err != nil {
		return reply{kind: '-', text: "read: " + err.Error()}
	}
	head = strings.TrimRight(head, "\r\n")
	r := reply{kind: head[0], text: head[1:]}
	if r.kind == '$' {
		n := 0
		fmt.Sscanf(r.text, "%d", &n)
		if n < 0 {
			r.text = "(nil)"
			return r
		}
		buf := make([]byte, n+2)
		if _, err := c.rd.Read(buf); err == nil {
			r.text = strings.TrimRight(string(buf), "\r\n")
		}
	}
	return r
}

func main() {
	key := flag.String("key", "foo", "要读的 key")
	seed := flag.String("seed", "172.31.0.10:7000", "第一个连的节点（故意选不属主的）")
	askOK := flag.Bool("ask", true, "收到 ASK 是否补一条 ASKING")
	follow := flag.Bool("follow", true, "收到 ASK 是否改发目标节点")
	movedOK := flag.Bool("moved", true, "是否处理 MOVED")
	newConn := flag.Bool("newconn", false, "每条命令新建连接（反例开关）")
	maxHop := flag.Int("max", 8, "最多几跳")
	flag.Parse()

	s := slot.Of(*key)
	cache := map[int]string{}
	addr := *seed
	fmt.Printf("key=%s slot=%d 起始节点=%s\n", *key, s, addr)

	nMoved, nAsk, hops := 0, 0, 0
	send := func(a string, args ...string) reply {
		hops++
		if *newConn {
			delete(pool, a)
		}
		return call(a, args...)
	}
	for hop := 1; hop <= *maxHop; hop++ {
		r := send(addr, "GET", *key)
		fmt.Printf("  %d) %-16s ← %s %s\n", hop, addr, string(r.kind), r.text)
		if r.kind == '+' || r.kind == '$' || r.kind == ':' {
			fmt.Printf("结果=%q 共 %d 次请求 MOVED=%d ASK=%d\n", r.text, hops, nMoved, nAsk)
			return
		}
		f := strings.Fields(r.text)
		if len(f) < 3 {
			fmt.Printf("结果=错误 %q 共 %d 次请求\n", r.text, hops)
			return
		}
		switch f[0] {
		case "MOVED":
			nMoved++
			if !*movedOK {
				fmt.Printf("结果=把 MOVED 甩给调用方 共 %d 次请求\n", hops)
				return
			}
			cache[s] = f[2] // 槽永久换主人：更新缓存
			addr = f[2]
		case "ASK":
			nAsk++
			if !*follow {
				fmt.Printf("结果=不认识 ASK 共 %d 次请求\n", hops)
				return
			}
			if !*askOK { // 跟过去但不带 ASKING：目标节点会把你送回属主，来回打转
				addr = f[2]
				continue
			}
			// ASKING 是「连接级的一次性标记」：必须和后面的命令走同一条连接。
			a := send(f[2], "ASKING")
			fmt.Printf("     %-16s ← %s %s（ASKING 放行，仅这条连接有效）\n", f[2], string(a.kind), a.text)
			addr = f[2]
		default:
			fmt.Printf("结果=错误 %q 共 %d 次请求\n", r.text, hops)
			return
		}
	}
	fmt.Printf("结果=打转 %d 跳仍未取到 MOVED=%d ASK=%d\n", hops, nMoved, nAsk)
}
