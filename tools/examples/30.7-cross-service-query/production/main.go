// 生产版：真 Redis 7.4.1 投影读模型。两个服务各存自己的有序集合，feed 是全局读模型。
// 用法：go run . -addr 127.0.0.1:56385 -mode seed
//       go run . -addr 127.0.0.1:56385 -mode query
//       go run . -addr 127.0.0.1:56385 -mode cursor -after 10
//       go run . -addr 127.0.0.1:56385 -mode stale        # 投影落后
//       go run . -addr 127.0.0.1:56385 -mode repair       # 补上落后的一条
//       go run . -addr 127.0.0.1:56385 -mode dry -prefix xq:30.7:lag3:
//       go run . -addr 127.0.0.1:56385 -mode badcursor -after oops
//       go run . -addr 127.0.0.1:1 -mode query            # 连不上
// 只用标准库手写一个极简 RESP 客户端；不删除任何键，seed/repair 均为覆盖式 ZADD。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	addr   = flag.String("addr", "127.0.0.1:56385", "Redis 地址")
	mode   = flag.String("mode", "query", "seed|query|cursor|stale|repair|dry|badcursor")
	after  = flag.String("after", "10", "游标：上一页最后一条的 rank")
	page   = flag.Int("page", 2, "页码，从 1 开始")
	size   = flag.Int("size", 10, "每页条数")
	prefix = flag.String("prefix", "xq:30.7:", "键前缀")
)

type redisConn struct {
	c *net.Conn
	r *bufio.Reader
}

func dial(a string) (*redisConn, error) {
	c, err := net.DialTimeout("tcp", a, 2*time.Second)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return &redisConn{c: &c, r: bufio.NewReader(c)}, nil
}

func (rc *redisConn) close() { _ = (*rc.c).Close() }

func (rc *redisConn) command(args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, s := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(s), s)
	}
	if _, err := (*rc.c).Write([]byte(b.String())); err != nil {
		return "", err
	}
	return rc.reply()
}

func (rc *redisConn) reply() (string, error) {
	line, err := rc.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	switch {
	case strings.HasPrefix(line, "-"):
		return "", fmt.Errorf("redis error: %s", line[1:])
	case strings.HasPrefix(line, "+"), strings.HasPrefix(line, ":"):
		return line[1:], nil
	case strings.HasPrefix(line, "$"):
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := rc.r.Read(buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case strings.HasPrefix(line, "*"):
		n, _ := strconv.Atoi(line[1:])
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			p, err := rc.reply()
			if err != nil {
				return "", err
			}
			parts = append(parts, p)
		}
		return strings.Join(parts, "\n"), nil
	}
	return line, nil
}

func (rc *redisConn) card(key string) (int, error) {
	s, err := rc.command("ZCARD", key)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(s)
}

func (rc *redisConn) zadd(key string, pairs ...string) error {
	args := append([]string{"ZADD", key}, pairs...)
	_, err := rc.command(args...)
	return err
}

func (rc *redisConn) zrange(key string, start, stop int) ([]int, error) {
	reply, err := rc.command("ZRANGE", key, strconv.Itoa(start), strconv.Itoa(stop))
	if err != nil {
		return nil, err
	}
	return parseMembers(reply), nil
}

func (rc *redisConn) zrevrange(key string, start, stop int) ([]int, error) {
	reply, err := rc.command("ZREVRANGE", key, strconv.Itoa(start), strconv.Itoa(stop))
	if err != nil {
		return nil, err
	}
	return parseMembers(reply), nil
}

func (rc *redisConn) zscore(key, member string) (string, error) {
	return rc.command("ZSCORE", key, member)
}

func parseMembers(reply string) []int {
	if reply == "" {
		return nil
	}
	out := []int{}
	for _, s := range strings.Split(reply, "\n") {
		if strings.HasPrefix(s, "r") {
			n, err := strconv.Atoi(strings.TrimPrefix(s, "r"))
			if err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

func member(rank int) string { return fmt.Sprintf("r%04d", rank) }

func belongsA(rank int) bool { return (rank*7)%20 < 12 }

func ranks(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return strings.Join(parts, ",")
}

func hitRate(truth, got []int) string {
	want := map[int]bool{}
	for _, x := range truth {
		want[x] = true
	}
	hit := 0
	for _, x := range got {
		if want[x] {
			hit++
		}
	}
	if len(truth) == 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", hit*100/len(truth))
}

func seed(rc *redisConn, p string) error {
	aArgs, bArgs, feedArgs := []string{}, []string{}, []string{}
	for r := 1; r <= 200; r++ {
		pair := []string{strconv.Itoa(r), member(r)}
		if belongsA(r) {
			aArgs = append(aArgs, pair...)
		} else {
			bArgs = append(bArgs, pair...)
		}
		feedArgs = append(feedArgs, strconv.Itoa(-r), member(r))
	}
	if err := rc.zadd(p+"svc:a", aArgs...); err != nil {
		return err
	}
	if err := rc.zadd(p+"svc:b", bArgs...); err != nil {
		return err
	}
	if err := rc.zadd(p+"feed", feedArgs...); err != nil {
		return err
	}
	ca, _ := rc.card(p + "svc:a")
	cb, _ := rc.card(p + "svc:b")
	cf, _ := rc.card(p + "feed")
	fmt.Printf("seed 完成：svc:a=%d svc:b=%d feed=%d（覆盖式 ZADD，可重复跑）\n", ca, cb, cf)
	return nil
}

func query(rc *redisConn, p string, n, sz int) error {
	start, stop := (n-1)*sz, n*sz-1
	truth, err := rc.zrevrange(p+"feed", start, stop)
	if err != nil {
		return err
	}
	pa, err := rc.zrange(p+"svc:a", start, stop)
	if err != nil {
		return err
	}
	pb, err := rc.zrange(p+"svc:b", start, stop)
	if err != nil {
		return err
	}
	naive := append(append([]int{}, pa...), pb...)
	sort.Ints(naive)
	if len(naive) > sz {
		naive = naive[:sz]
	}
	fmt.Printf("第 %d 页：读模型=%s  naive=%s  命中率=%s（每服务取 %d 条）\n",
		n, ranks(truth), ranks(naive), hitRate(truth, naive), sz)
	return nil
}

func cursor(rc *redisConn, p, a string, sz int) error {
	n, err := strconv.Atoi(a)
	if err != nil {
		return err
	}
	// feed 的 score 是 -rank；ZREVRANGEBYSCORE 从大到小，先返回 rank=n+1。
	reply, err := rc.command("ZREVRANGEBYSCORE", p+"feed", "("+strconv.Itoa(-n), "-inf",
		"LIMIT", "0", strconv.Itoa(sz))
	if err != nil {
		return err
	}
	fmt.Printf("after=%d：%s（ZREVRANGEBYSCORE 只取 %d 条，成本不随页数增长）\n",
		n, ranks(parseMembers(reply)), sz)
	return nil
}

func dryRun(rc *redisConn, p string) error {
	cf, err := rc.card(p + "feed")
	if err != nil {
		return err
	}
	source := map[int]bool{}
	for _, key := range []string{p + "svc:a", p + "svc:b", p + "svc:late"} {
		reply, err := rc.command("ZRANGE", key, "0", "-1")
		if err != nil {
			return err
		}
		for _, r := range parseMembers(reply) {
			source[r] = true
		}
	}
	missing := []int{}
	for r := range source {
		s, err := rc.zscore(p+"feed", member(r))
		if err != nil {
			return err
		}
		if s == "" {
			missing = append(missing, r)
		}
	}
	sort.Ints(missing)
	fmt.Printf("DRY-RUN：feed 现有 %d 条，服务侧 %d 条，待补 %d 条 %s；未执行任何 ZADD（可退）\n",
		cf, len(source), len(missing), ranks(missing))
	return nil
}

func main() {
	flag.Parse()
	rc, err := dial(*addr)
	if err != nil {
		fmt.Printf("连接 Redis 失败：%v\n", err)
		os.Exit(1)
	}
	defer rc.close()

	switch *mode {
	case "seed":
		err = seed(rc, *prefix)
	case "query":
		for p := 1; p <= 5; p++ {
			if err = query(rc, *prefix, p, *size); err != nil {
				break
			}
		}
	case "cursor":
		err = cursor(rc, *prefix, *after, *size)
	case "badcursor":
		err = cursor(rc, *prefix, *after, *size)
		if err != nil {
			fmt.Printf("游标解析失败：%v\n", err)
			os.Exit(2)
		}
	case "stale":
		err = rc.zadd(*prefix+"svc:late", "201", "r0201")
		if err != nil {
			break
		}
		ca, _ := rc.card(*prefix + "svc:late")
		cf, _ := rc.card(*prefix + "feed")
		score, _ := rc.zscore(*prefix+"feed", "r0201")
		if score == "" {
			score = "<nil>"
		}
		fmt.Printf("投影落后：服务已有 %d 条，feed 只有 %d 条，ZSCORE(r0201)=%s\n", ca, cf, score)
	case "repair":
		err = rc.zadd(*prefix+"feed", "-201", "r0201")
		if err != nil {
			break
		}
		cf, _ := rc.card(*prefix + "feed")
		got, _ := rc.zrevrange(*prefix+"feed", 0, 0)
		fmt.Printf("补投影后：feed ZCARD=%d，ZREVRANGE 0 0 = %s\n", cf, ranks(got))
	case "dry":
		err = dryRun(rc, *prefix)
	default:
		err = fmt.Errorf("未知 mode=%q", *mode)
	}
	if err != nil {
		fmt.Printf("执行失败：%v\n", err)
		os.Exit(3)
	}
}
