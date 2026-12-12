// 41.0 原理版：不借助任何客户端库，直接对 TCP 说 RESP 协议，
// 看清「一条命令 = 一次往返」，以及 pipeline / MGET 为什么能把 n 次往返压成 1 次。
//
// 跑之前先起一个一次性实例（不要对着存了数据的实例跑，程序会 FLUSHDB）：
//
//	redis-server --port 6400 --save '' --appendonly no --daemonize yes
//	go run .
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// encode 把一条命令编成 RESP 的「数组 + 批量字符串」。
// SET greeting hello 在线上就是这 37 个字节：
//
//	*3\r\n$3\r\nSET\r\n$8\r\ngreeting\r\n$5\r\nhello\r\n
//
// 第一个 *3 是「这条命令有 3 段」，每个 $n 是「接下来 n 个字节是一个参数」。
func encode(args ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	return []byte(b.String())
}

// readReply 读一条回复。Redis 的回复有五种前缀，这里都认：
// + 简单字符串  - 错误  : 整数  $ 批量字符串  * 数组（里面还可以套上面四种）
func readReply(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", io.ErrUnexpectedEOF
	}
	switch line[0] {
	case '+', '-', ':':
		return line[1:], nil
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 { // $-1 表示 nil，key 不存在
			return "(nil)", nil
		}
		buf := make([]byte, n+2) // +2 是结尾的 \r\n
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case '*':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "(nil array)", nil
		}
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			v, err := readReply(r)
			if err != nil {
				return "", err
			}
			parts = append(parts, v)
		}
		return "[" + strings.Join(parts, " ") + "]", nil
	}
	return "", fmt.Errorf("不认识的回复前缀：%q", line)
}

// do 发一条命令并等一条回复——一次 write、一次 read，就是一次往返（RTT）。
func do(c net.Conn, r *bufio.Reader, args ...string) (string, error) {
	if _, err := c.Write(encode(args...)); err != nil {
		return "", err
	}
	return readReply(r)
}

func dial(addr string) (net.Conn, *bufio.Reader) {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		fmt.Printf("连不上 %s：%v\n先起实例：redis-server --port 6400 --save '' --appendonly no --daemonize yes\n", addr, err)
		os.Exit(1)
	}
	return c, bufio.NewReader(c)
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6400"
	}

	// ① 第一件事：把一条命令在网络上长什么样打出来。
	fmt.Printf("== ① 一条 SET 在网络上就是这串字节 ==\n")
	fmt.Printf("%q\n\n", string(encode("SET", "greeting", "hello")))

	c, r := dial(addr)
	defer c.Close()
	do(c, r, "FLUSHDB")
	fmt.Printf("SET greeting hello → %s\n", must(do(c, r, "SET", "greeting", "hello")))
	fmt.Printf("GET greeting     → %s\n", must(do(c, r, "GET", "greeting")))
	fmt.Printf("GET nosuchkey    → %s   ← $-1，客户端库把它翻译成 redis.Nil\n\n",
		must(do(c, r, "GET", "nosuchkey")))

	// 准备 1000 个 key，三组实验读同一批数据，只有「怎么发」不同。
	for i := 0; i < 1000; i++ {
		do(c, r, "SET", fmt.Sprintf("k:%d", i), "v")
	}

	// ② 逐条：1000 条命令，1000 次 write + 1000 次 read。
	t0 := time.Now()
	for i := 0; i < 1000; i++ {
		do(c, r, "GET", fmt.Sprintf("k:%d", i))
	}
	oneByOne := time.Since(t0)

	// ③ pipeline：1000 条命令一次写完，再一次性读完 1000 条回复。
	//    往返只有 1 次，但服务器仍要一条一条执行（命令本身没变快）。
	t0 = time.Now()
	var batch []byte
	for i := 0; i < 1000; i++ {
		batch = append(batch, encode("GET", fmt.Sprintf("k:%d", i))...)
	}
	c.Write(batch)
	for i := 0; i < 1000; i++ {
		readReply(r)
	}
	pipeline := time.Since(t0)

	// ④ MGET：一条命令带 1000 个 key，往返 1 次，服务器内部一个循环取完。
	//    注意它是「一条 O(N) 命令」，和 pipeline 的单线程代价不同（见正文）。
	keys := []string{"MGET"}
	for i := 0; i < 1000; i++ {
		keys = append(keys, fmt.Sprintf("k:%d", i))
	}
	t0 = time.Now()
	do(c, r, keys...)
	mget := time.Since(t0)

	fmt.Printf("== ② 拿 1000 个 key 做同一件事，只改「怎么发」 ==\n")
	fmt.Printf("%-28s %10s %10s\n", "做法", "总耗时", "折算每条")
	fmt.Printf("%-28s %10s %10s\n", "逐条 GET（1000 次往返）", ms(oneByOne), us(oneByOne/1000))
	fmt.Printf("%-28s %10s %10s\n", "pipeline（1 次往返）", ms(pipeline), us(pipeline/1000))
	fmt.Printf("%-28s %10s %10s\n", "MGET 1000 个 key（1 次往返）", ms(mget), us(mget/1000))
	fmt.Printf("\n往返省下的倍数：%.1fx（逐条 / pipeline）\n", float64(oneByOne)/float64(pipeline))
	fmt.Printf("这些数会漂：loopback 上单次往返 30–70µs，取决于机器负载；\n")
	fmt.Printf("不变的是比例——逐条的时间几乎全是 1000 次往返的排队等待。\n")
}

func must(s string, err error) string {
	if err != nil {
		return "ERR " + err.Error()
	}
	return s
}

func ms(d time.Duration) string { return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000) }
func us(d time.Duration) string { return fmt.Sprintf("%.1fµs", float64(d.Nanoseconds())/1000) }
