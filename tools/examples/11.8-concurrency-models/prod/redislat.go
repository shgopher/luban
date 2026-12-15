// 11.8 生产版第二幕：真 Redis 单 Reactor 上量"回调被阻塞"和"连接数上限"。
// 只用 Go 标准库，手写 RESP（Redis 客户端与服务端之间的文本协议）请求。
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

type client struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(addr string) (*client, error) {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return nil, err
	}
	return &client{conn: c, r: bufio.NewReader(c)}, nil
}

func (c *client) do(args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(c.conn, b.String()); err != nil {
		return "", err
	}
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func main() {
	addr := "127.0.0.1:36379"
	if len(os.Args) > 1 {
		addr = os.Args[1]
	}

	c, err := dial(addr)
	if err != nil {
		fmt.Println("connect error:", err)
		os.Exit(1)
	}
	defer c.conn.Close()

	// 1) 正常路径：50 次 PING，打印最小/平均/最大。
	var sum, min, max time.Duration
	for i := 0; i < 50; i++ {
		t0 := time.Now()
		reply, err := c.do("PING")
		d := time.Since(t0)
		if err != nil || reply != "+PONG" {
			fmt.Println("ping error:", err, reply)
			os.Exit(1)
		}
		if i == 0 || d < min {
			min = d
		}
		if d > max {
			max = d
		}
		sum += d
	}
	fmt.Printf("ping n=50 min_us=%d avg_us=%d max_us=%d\n",
		min.Microseconds(), (sum / 50).Microseconds(), max.Microseconds())

	// 2) 阻塞回调：Lua 忙循环占住 Redis 唯一的事件循环，紧接着的 PING 必须等它算完。
	// Redis 7.4 默认禁用 DEBUG 命令，所以用 EVAL 跑一段纯计算脚本来制造"慢回调"。
	slow, err := dial(addr)
	if err != nil {
		fmt.Println("slow connect error:", err)
		os.Exit(1)
	}
	script := "local i=0 while i<30000000 do i=i+1 end return i"
	sent := make(chan struct{})
	scriptStart := time.Now()
	var scriptReply string
	go func() {
		scriptReply, _ = slow.do("EVAL", script, "0")
		close(sent)
	}()
	time.Sleep(50 * time.Millisecond) // 让慢脚本先排进 Redis 的命令队列
	t0 := time.Now()
	reply, err := c.do("PING")
	d := time.Since(t0)
	<-sent
	scriptDur := time.Since(scriptStart)
	slow.conn.Close()
	fmt.Printf("slow_script reply=%q total_ms=%d\n", scriptReply, scriptDur.Milliseconds())
	fmt.Printf("blocked_ping reply=%q wait_ms=%d err=%v\n", reply, d.Milliseconds(), err)

	// 3) 连接数上限：maxclients=10，再开 12 条连接，看第几条被拒。
	if r, err := c.do("CONFIG", "SET", "maxclients", "10"); err != nil || !strings.HasPrefix(r, "+OK") {
		fmt.Println("config set error:", err, r)
		os.Exit(1)
	}
	fmt.Println("config maxclients=10")
	rejected := 0
	var firstErr string
	var held []*client // 必须同时握住连接；开一条关一条永远碰不到上限
	for i := 0; i < 12; i++ {
		tmp, err := dial(addr)
		if err != nil {
			rejected++
			if firstErr == "" {
				firstErr = err.Error()
			}
			continue
		}
		r, err := tmp.do("PING")
		if err != nil || strings.HasPrefix(r, "-ERR") {
			rejected++
			if firstErr == "" {
				firstErr = r
			if err != nil {
				firstErr = fmt.Sprintf("%s %s", r, err)
			}
			}
			tmp.conn.Close()
			continue
		}
		held = append(held, tmp)
	}
	fmt.Printf("clients_opened=12 accepted=%d rejected=%d first_error=%q\n",
		len(held), rejected, firstErr)
	for _, h := range held {
		h.conn.Close()
	}

	// 4) 可退：用原来那条连接把参数改回去。
	r, err := c.do("CONFIG", "SET", "maxclients", "10000")
	fmt.Printf("rollback reply=%q err=%v\n", r, err)
}
