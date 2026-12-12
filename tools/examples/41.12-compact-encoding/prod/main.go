// 41.12 生产版：在真 Redis 上看编码、量内存、把连锁更新跑出来。
//
// 只用标准库（自己拼 RESP 协议），不依赖 go-redis，方便对着任意版本的 Redis 跑。
//
// 三条子命令：
//
//	go run . encodings   # 需要 Redis 8.x：看 OBJECT ENCODING / MEMORY USAGE / DEBUG OBJECT
//	go run . degrade     # 需要 Redis 8.x：一个字段多 1 字节，整个 hash 退化；删回去不会自己变回来
//	go run . cascade     # 需要 Redis 3.0（ziplist 时代的列表）：量「连锁更新」的耗时
//
// 连接地址用环境变量 REDIS_ADDR，默认 127.0.0.1:6379。
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 一个够用的 RESP 客户端 ----------

type client struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(addr string) *client {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println("连不上", addr, "：", err)
		fmt.Println("先把 Redis 起起来：docker run -d --rm --name r41 -p 6379:6379 redis:8.10.2")
		os.Exit(1)
	}
	return &client{conn: c, r: bufio.NewReader(c)}
}

// send 只发不收，用来做 pipeline。
func (c *client) send(args ...string) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	c.conn.Write([]byte(b.String()))
}

// recv 读一条回复，统一成 string（数组用 " | " 拼起来，够看就行）。
func (c *client) recv() string {
	line, err := c.r.ReadString('\n')
	if err != nil {
		panic(err)
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return ""
	}
	switch line[0] {
	case '+':
		return line[1:]
	case '-':
		return "ERR " + line[1:]
	case ':':
		return line[1:]
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return ""
		}
		buf := make([]byte, n+2)
		if _, err := readFull(c.r, buf); err != nil {
			panic(err)
		}
		return string(buf[:n])
	case '*':
		n, _ := strconv.Atoi(line[1:])
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			parts = append(parts, c.recv())
		}
		return strings.Join(parts, " | ")
	}
	return line
}

func readFull(r *bufio.Reader, b []byte) (int, error) {
	got := 0
	for got < len(b) {
		n, err := r.Read(b[got:])
		got += n
		if err != nil {
			return got, err
		}
	}
	return got, nil
}

func (c *client) do(args ...string) string {
	c.send(args...)
	return c.recv()
}

func (c *client) pipeSend(n int, build func(i int) []string) {
	for i := 0; i < n; i++ {
		c.send(build(i)...)
	}
	for i := 0; i < n; i++ {
		c.recv()
	}
}

// ---------- 1. 编码与内存 ----------

func val(n int) string { return strings.Repeat("x", n) }

func row(c *client, label, key string) {
	typ := strings.Split(c.do("TYPE", key), " ")[0]
	n := ""
	switch typ {
	case "list":
		n = c.do("LLEN", key)
	case "hash":
		n = c.do("HLEN", key)
	case "set":
		n = c.do("SCARD", key)
	case "zset":
		n = c.do("ZCARD", key)
	}
	enc := c.do("OBJECT", "ENCODING", key)
	mem := c.do("MEMORY", "USAGE", key)
	per := ""
	if cnt, err := strconv.Atoi(n); err == nil && cnt > 0 {
		if m, err := strconv.Atoi(mem); err == nil {
			per = strconv.Itoa(m/cnt) + " B/项"
		}
	}
	fmt.Printf("  %-28s %-9s %-10s %-10s %-8s %s\n", label, typ, n, enc, mem, per)
}

func encodings(c *client) {
	fmt.Println("Redis 版本:", ver(c))
	// 先把阈值恢复成默认值，保证重跑结果一致
	c.do("CONFIG", "SET", "list-max-listpack-size", "-2")
	c.do("CONFIG", "SET", "hash-max-listpack-entries", "512")
	c.do("CONFIG", "SET", "hash-max-listpack-value", "64")
	fmt.Println("\n  key                          type      count      encoding   bytes    每项")
	fmt.Println("  --------------------------------------------------------------------------")

	c.do("DEL", "l30")
	c.pipeSend(30, func(i int) []string { return []string{"RPUSH", "l30", val(240)} })
	row(c, "list 30 项 × 240 字节", "l30")

	c.do("DEL", "l200")
	c.pipeSend(200, func(i int) []string { return []string{"RPUSH", "l200", val(49)} })
	row(c, "list 200 项 × 49 字节", "l200")
	fmt.Println("    DEBUG OBJECT:", qlInfo(c.do("DEBUG", "OBJECT", "l200")))

	c.do("DEL", "lbig")
	c.do("RPUSH", "lbig", strings.Repeat("b", 9000))
	row(c, "list 1 项 × 9000 字节", "lbig")
	fmt.Println("    DEBUG OBJECT:", qlInfo(c.do("DEBUG", "OBJECT", "lbig")))

	v64 := val(64)
	c.do("DEL", "h512")
	c.pipeSend(512, func(i int) []string { return []string{"HSET", "h512", "f" + strconv.Itoa(i), v64} })
	row(c, "hash 512 字段 × 64 字节", "h512")
	c.do("HSET", "h512", "one_more", val(65))
	row(c, "  再加 1 个 65 字节字段", "h512")

	c.do("DEL", "s100")
	c.pipeSend(100, func(i int) []string { return []string{"SADD", "s100", strconv.Itoa(i)} })
	row(c, "set 100 个整数", "s100")
	c.pipeSend(413, func(i int) []string { return []string{"SADD", "s100", strconv.Itoa(100 + i)} })
	row(c, "set 513 个整数", "s100")

	c.do("DEL", "s100str")
	c.pipeSend(100, func(i int) []string { return []string{"SADD", "s100str", "s" + strconv.Itoa(i)} })
	row(c, "set 100 个字符串", "s100str")

	c.do("DEL", "z40")
	c.pipeSend(40, func(i int) []string { return []string{"ZADD", "z40", strconv.Itoa(i), "m" + strconv.Itoa(i)} })
	row(c, "zset 40 项", "z40")
	c.pipeSend(90, func(i int) []string { return []string{"ZADD", "z40", strconv.Itoa(41 + i), "m" + strconv.Itoa(41+i)} })
	row(c, "zset 130 项", "z40")

	fmt.Println("\n  当前阈值：")
	for _, k := range []string{"list-max-listpack-size", "hash-max-listpack-entries",
		"hash-max-listpack-value", "set-max-listpack-entries", "set-max-intset-entries",
		"zset-max-listpack-entries"} {
		fmt.Printf("    %-28s = %s\n", k, c.do("CONFIG", "GET", k))
	}
}

// qlInfo 从 DEBUG OBJECT 里挑出节点数那几项。
func qlInfo(s string) string {
	var keep []string
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "ql_") {
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		return "(不是 quicklist，无 ql_* 字段)"
	}
	return strings.Join(keep, " ")
}

func ver(c *client) string {
	info := c.do("INFO", "server")
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	return "?"
}

// ---------- 2. 一个字段 65 字节，整个 hash 退化 ----------

func degrade(c *client) {
	fmt.Println("Redis 版本:", ver(c))
	c.do("CONFIG", "SET", "hash-max-listpack-entries", "512")
	c.do("CONFIG", "SET", "hash-max-listpack-value", "64")
	v64 := val(64)

	c.do("DEL", "sess")
	fmt.Println("\n① 新建 513 个字段的 hash（每个值 64 字节）")
	c.pipeSend(512, func(i int) []string { return []string{"HSET", "sess", "f" + strconv.Itoa(i), v64} })
	fmt.Printf("   512 字段: encoding=%s memory=%s B (每字段 %s B)\n",
		c.do("OBJECT", "ENCODING", "sess"), c.do("MEMORY", "USAGE", "sess"),
		perField(c, "sess", 512))
	c.do("HSET", "sess", "f512", v64)
	fmt.Printf("   513 字段: encoding=%s memory=%s B (每字段 %s B)\n",
		c.do("OBJECT", "ENCODING", "sess"), c.do("MEMORY", "USAGE", "sess"),
		perField(c, "sess", 513))

	fmt.Println("\n② 把字段删回 5 个：编码会自己退回 listpack 吗")
	c.pipeSend(508, func(i int) []string { return []string{"HDEL", "sess", "f" + strconv.Itoa(5+i)} })
	fmt.Printf("   删到 5 字段: encoding=%s memory=%s B\n",
		c.do("OBJECT", "ENCODING", "sess"), c.do("MEMORY", "USAGE", "sess"))

	c.do("DEL", "fresh")
	c.pipeSend(5, func(i int) []string { return []string{"HSET", "fresh", "f" + strconv.Itoa(i), v64} })
	fmt.Printf("   新建同样 5 字段: encoding=%s memory=%s B\n",
		c.do("OBJECT", "ENCODING", "fresh"), c.do("MEMORY", "USAGE", "fresh"))

	fmt.Println("\n③ 想让它回到 listpack：只能重建这个 key（读出来再写一遍）")
	v := c.do("HGETALL", "sess")
	kv := strings.Split(v, " | ")
	c.do("DEL", "sess")
	for i := 0; i+1 < len(kv); i += 2 {
		c.do("HSET", "sess", kv[i], kv[i+1])
	}
	fmt.Printf("   重建后: encoding=%s memory=%s B（内容与①的 5 字段完全一致）\n",
		c.do("OBJECT", "ENCODING", "sess"), c.do("MEMORY", "USAGE", "sess"))
}

func perField(c *client, key string, n int) string {
	m, _ := strconv.Atoi(c.do("MEMORY", "USAGE", key))
	if n == 0 {
		return "?"
	}
	return strconv.Itoa(m / n)
}

// ---------- 3. 把连锁更新跑出来（Redis 3.0 的列表 = 一块 ziplist） ----------

func cascade(c *client) {
	fmt.Println("Redis 版本:", ver(c))
	// Redis 3.0 的列表是一整块 ziplist，节点数和单项大小由这两个配置卡住。
	// 默认 512 项 / 64 字节，量不出差别；这里放开，才能看见 5000 项一起被改写。
	fmt.Println("  放开上限:", c.do("CONFIG", "SET", "list-max-ziplist-entries", "20000"),
		c.do("CONFIG", "SET", "list-max-ziplist-value", "1000"))

	const n = 5000
	const big = 300

	run := func(dataLen, rounds int) []time.Duration {
		var out []time.Duration
		for r := 0; r < rounds; r++ {
			c.do("DEL", "L")
			val := strings.Repeat("a", dataLen)
			c.pipeSend(n, func(i int) []string { return []string{"RPUSH", "L", val} })
			start := time.Now()
			c.do("LPUSH", "L", strings.Repeat("z", big))
			out = append(out, time.Since(start))
		}
		return out
	}

	report := func(name string, total int, d []time.Duration) float64 {
		ms := make([]float64, len(d))
		for i, x := range d {
			ms[i] = float64(x.Microseconds()) / 1000
		}
		sort.Float64s(ms)
		var s []string
		for _, x := range ms {
			s = append(s, fmt.Sprintf("%.1f", x))
		}
		fmt.Printf("  %s（每项总长 %d 字节）: %s ms，中位 %.1f ms\n",
			name, total, strings.Join(s, " "), ms[len(ms)/2])
		return ms[len(ms)/2]
	}

	// 项总长 = prevlen(1) + 编码头(2) + 内容长度；内容 237 → 240，内容 247 → 250
	base240 := run(237, 5)
	fmt.Println("\n  ① 每项 240 字节：插入后第一项变 244，仍 ≤253，连锁当场断")
	fmt.Println("     编码 =", c.do("OBJECT", "ENCODING", "L"), " 项数 =", c.do("LLEN", "L"))

	base250 := run(247, 5)
	fmt.Println("\n  ② 每项 250 字节：插入后第一项变 254，越过 253，一路传到最后")
	fmt.Println("     编码 =", c.do("OBJECT", "ENCODING", "L"), " 项数 =", c.do("LLEN", "L"))

	fmt.Println()
	a := report("①", 240, base240)
	b := report("②", 250, base250)
	fmt.Printf("\n  同样一次 LPUSH：%.1f ms vs %.1f ms，相差 %.0f 倍。\n", a, b, b/a)
	fmt.Println("  差别只来自原有元素长度差了 3 个字节（237 vs 247）。")
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	c := dial(addr)
	mode := "encodings"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "encodings":
		encodings(c)
	case "degrade":
		degrade(c)
	case "cascade":
		cascade(c)
	default:
		fmt.Println("用法: go run . [encodings|degrade|cascade]")
	}
}
