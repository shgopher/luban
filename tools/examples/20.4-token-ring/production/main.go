// 20.4 生产版：Redis 7.4.1 维护环成员、令牌纪元与 fencing。
// 真容器 + 真 EVAL 原子脚本 + 两条失败路径 + dry-run / 降级可退；只用 Go 标准库。
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type redis struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialRedis(addr string) (*redis, error) {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return nil, err
	}
	return &redis{conn: conn, r: bufio.NewReader(conn)}, nil
}

func (c *redis) close() { c.conn.Close() }

func (c *redis) readValue() (string, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("空 RESP 行")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "<nil>", nil
		}
		buf := make([]byte, n+2)
		if _, err = io.ReadFull(c.r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			v, err := c.readValue()
			if err != nil {
				return "", err
			}
			parts = append(parts, v)
		}
		return strings.Join(parts, "|"), nil
	default:
		return "", fmt.Errorf("未知 RESP 类型 %q", line[0])
	}
}

func (c *redis) do(args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	return c.readValue()
}

// 一次进入：持有者匹配 + 纪元匹配 + 推进到后继，三条在一个 EVAL 里原子完成。
const enterScript = `
local holder = redis.call('GET', KEYS[1])
if not holder then return 'NO_TOKEN' end
local h, ep = string.match(holder, '([^:]+):(%d+)')
if not h then return 'BAD_TOKEN:'..holder end
if h == 'CENTRAL' then return 'DEGRADED_CENTRAL' end
if h ~= ARGV[1] then return 'NOT_YOUR_TURN:'..h end
if tonumber(ep) ~= tonumber(ARGV[2]) then return 'STALE_EPOCH:have='..ep..' want='..ARGV[2] end
local members = redis.call('LRANGE', KEYS[2], 0, -1)
for i, m in ipairs(members) do
  if m == h then
    local nxt = members[(i % #members) + 1]
    redis.call('SET', KEYS[1], nxt..':'..ep)
    redis.call('RPUSH', KEYS[3], ARGV[3]..' @'..h..'->'..nxt..' epoch='..ep)
    return 'ENTER_OK:holder='..nxt..':epoch='..ep
  end
end
return 'BAD_RING'
`

// 令牌重建：SETNX 抢唯一重建权，INCR 纪元，旧令牌自动失效。
const recoverScript = `
if redis.call('SETNX', KEYS[3], '1') == 0 then return 'ALREADY_RECOVERING' end
redis.call('EXPIRE', KEYS[3], 10)
local ep = redis.call('INCR', KEYS[2])
local members = redis.call('LRANGE', KEYS[1], 0, -1)
redis.call('SET', KEYS[4], members[1]..':'..ep)
redis.call('DEL', KEYS[3])
return 'RECOVERED:holder='..members[1]..':epoch='..ep
`

var (
	tokenKey = "luban204:token"
	ringKey  = "luban204:ring"
	epochKey = "luban204:epoch"
	logKey   = "luban204:log"
	lockKey  = "luban204:recovering"
	modeKey  = "luban204:mode"
)

func fail(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
	os.Exit(3)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:16379", "Redis 地址")
	mode := flag.String("mode", "show", "init|enter|loss|recover|show|degrade|restore|dry-run")
	id := flag.String("id", "A", "请求进入的节点")
	epoch := flag.Int("epoch", 1, "请求携带的令牌纪元")
	note := flag.String("note", "op", "进入临界区做什么")
	flag.Parse()

	if *mode == "dry-run" {
		fmt.Println("DRY-CFG 不写 Redis，仅打印将要使用的配置：")
		fmt.Printf("  ring=%s token=%s epoch=%s log=%s lock=%s\n", ringKey, tokenKey, epochKey, logKey, lockKey)
		fmt.Println("  Redis=7.4.1 DB=0；ENTER/RECOVER 均为 EVAL 原子脚本；降级写 mode=central")
		return
	}

	c, err := dialRedis(*addr)
	if err != nil {
		fmt.Printf("ERR 连接 Redis 失败（%s）：%v\n", *addr, err)
		os.Exit(2)
	}
	defer c.close()

	switch *mode {
	case "init":
		for _, k := range []string{tokenKey, ringKey, epochKey, logKey, lockKey, modeKey} {
			if _, err = c.do("DEL", k); err != nil {
				fmt.Printf("ERR DEL %s: %v\n", k, err)
				os.Exit(2)
			}
		}
		c.do("RPUSH", ringKey, "A", "B", "C")
		c.do("SET", epochKey, "1")
		c.do("SET", tokenKey, "A:1")
		c.do("SET", modeKey, "ring")
		fmt.Println("READY ring=A,B,C token=A:1 epoch=1 mode=ring")

	case "enter":
		res, err := c.do("EVAL", enterScript, "3", tokenKey, ringKey, logKey, *id, strconv.Itoa(*epoch), *note)
		if err != nil {
			fmt.Printf("ERR EVAL: %v\n", err)
			os.Exit(2)
		}
		fmt.Printf("enter id=%s epoch=%d note=%s -> %s\n", *id, *epoch, *note, res)
		if !strings.HasPrefix(res, "ENTER_OK") {
			os.Exit(3)
		}

	case "loss":
		c.do("DEL", tokenKey)
		fmt.Println("FAULT token=missing（模拟持有者崩溃，令牌没能传出去）")

	case "recover":
		res, err := c.do("EVAL", recoverScript, "4", ringKey, epochKey, lockKey, tokenKey)
		if err != nil {
			fmt.Printf("ERR EVAL: %v\n", err)
			os.Exit(2)
		}
		fmt.Println("recover ->", res)
		if !strings.HasPrefix(res, "RECOVERED") {
			os.Exit(3)
		}

	case "show":
		tok, _ := c.do("GET", tokenKey)
		ep, _ := c.do("GET", epochKey)
		ring, _ := c.do("LRANGE", ringKey, "0", "-1")
		md, _ := c.do("GET", modeKey)
		entries, _ := c.do("LRANGE", logKey, "0", "-1")
		fmt.Printf("token=%s epoch=%s mode=%s ring=%s\n", tok, ep, md, ring)
		if entries == "<nil>" || entries == "" {
			fmt.Println("log=(empty)")
		} else {
			for _, e := range strings.Split(entries, "|") {
				fmt.Println("log:", e)
			}
		}

	case "degrade":
		c.do("SET", tokenKey, "CENTRAL:0")
		c.do("SET", modeKey, "central")
		fmt.Println("DEGRADED mode=central token=CENTRAL:0（互斥改由集中式协调者授权）")

	case "restore":
		ep, _ := c.do("GET", epochKey)
		c.do("SET", tokenKey, "A:"+ep)
		c.do("SET", modeKey, "ring")
		fmt.Printf("RESTORED mode=ring token=A:%s\n", ep)

	default:
		fail("未知 mode=%s", *mode)
	}
}
