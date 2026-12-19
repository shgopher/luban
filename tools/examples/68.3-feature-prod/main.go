// 68.3-feature-prod：真实 Redis 7.4.12 上，把准实时特征“预计算成读”的生产链路。
// 流程：流式聚合 worker 用 Lua 原子维护 5 分钟事件时间窗口，结果写入特征 key（带 EX）；
// 决策服务在请求里只 GET 特征 key（10ms 超时），失败（超时 / 缺失 / 过期）就降级只用离线+实时两档；
// 可退：cfg:nrt_enabled 开关整档关掉，cfg:nrt_dryrun 开关只读不参与打分。
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// 够用就好的 Redis 客户端：只用标准库说 RESP 文本协议（生产上换 go-redis）。
// ---------------------------------------------------------------------------

type redis struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(addr string, timeout time.Duration) (*redis, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return &redis{conn: c, r: bufio.NewReader(c)}, nil
}

func (x *redis) close() { _ = x.conn.Close() }

func (x *redis) do(args ...string) (any, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := x.conn.Write([]byte(b.String())); err != nil {
		return nil, err
	}
	return x.read()
}

func (x *redis) doTimeout(d time.Duration, args ...string) (any, error) {
	_ = x.conn.SetDeadline(time.Now().Add(d))
	defer func() { _ = x.conn.SetDeadline(time.Time{}) }()
	return x.do(args...)
}

func (x *redis) read() (any, error) {
	line, err := x.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, errors.New("empty reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return nil, errors.New(line[1:])
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil // nil bulk：key 不存在
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(x.r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, _ := strconv.Atoi(line[1:])
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := x.read()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown reply: %q", line)
}

// ---------------------------------------------------------------------------
// 特征定义：事件时间 5 分钟滑动窗口，按用户聚合；数值越大风险越高。
// ---------------------------------------------------------------------------

const (
	now            = 300 // 决策时点（秒），与原理版同一组事件
	windowSec      = 300 // 5 分钟窗口
	featureTTL     = "3600"
	staleAfter     = 30 // 特征超过 30 秒没更新就当作过期
	offScore       = 0.30
	rtScore        = 0.50
	decisionCutoff = 0.50
)

// luaAggregate：一条事件进来，原子地 ①入 ZSET ②裁掉过窗事件 ③按 [now-win, now] 重算笔数与金额
// ④写特征 key（预计算成读）。KEYS[1]=窗口 ZSET，KEYS[2]=特征结果 key。
const luaAggregate = `
local ts = tonumber(ARGV[1])
local now = tonumber(ARGV[4])
local left = now - tonumber(ARGV[5])
redis.call('ZADD', KEYS[1], ts, ARGV[3] .. ':' .. ARGV[2] .. ':' .. ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', '(' .. tostring(left))
local items = redis.call('ZRANGEBYSCORE', KEYS[1], tostring(left), tostring(now))
local count, sum = 0, 0
for _, m in ipairs(items) do
  local amt = string.match(m, '^[^:]+:(%d+):')
  if amt then
    count = count + 1
    sum = sum + tonumber(amt)
  end
end
redis.call('SET', KEYS[2], string.format('%d,%d,%d', count, sum, now), 'EX', ARGV[6])
return {count, sum}
`

type nrtFeature struct {
	count, sum int
	updatedAt  int64
}

func parseNRT(s string) (nrtFeature, bool) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return nrtFeature{}, false
	}
	c, e1 := strconv.Atoi(parts[0])
	sm, e2 := strconv.Atoi(parts[1])
	u, e3 := strconv.ParseInt(parts[2], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return nrtFeature{}, false
	}
	return nrtFeature{count: c, sum: sm, updatedAt: u}, true
}

// nrtValue 把窗口金额折算成 0–1 的风险分：2000 元封顶。
func nrtValue(f nrtFeature) float64 {
	v := float64(f.sum) / 2000.0
	if v > 1 {
		v = 1
	}
	return v
}

type config struct {
	enabled bool
	dryrun  bool
}

func loadConfig(x *redis) config {
	c := config{enabled: true}
	if v, err := x.do("GET", "cfg:nrt_enabled"); err == nil {
		if s, ok := v.(string); ok && s == "0" {
			c.enabled = false
		}
	}
	if v, err := x.do("GET", "cfg:nrt_dryrun"); err == nil {
		if s, ok := v.(string); ok && s == "1" {
			c.dryrun = true
		}
	}
	return c
}

type decision struct {
	score    float64
	verdict  string
	degraded string
	nrt      *nrtFeature
	shadow   float64
	latency  time.Duration
}

func verdict(score float64) string {
	if score > decisionCutoff {
		return "拦截"
	}
	return "放行"
}

func decide(x *redis, cfg config, user string, timeout time.Duration) decision {
	start := time.Now()
	off, rt := offScore, rtScore
	twoTier := func(d decision) decision {
		d.score = (off + rt) / 2
		d.verdict = verdict(d.score)
		d.latency = time.Since(start)
		return d
	}
	if !cfg.enabled {
		return twoTier(decision{degraded: "nrt_disabled"})
	}
	key := "feat:nrt:v2:" + user + ":tx300"
	raw, err := x.doTimeout(timeout, "GET", key)
	d := decision{}
	switch {
	case err != nil:
		d.degraded = "timeout"
	case raw == nil:
		d.degraded = "missing"
	default:
		f, ok := parseNRT(fmt.Sprint(raw))
		if !ok {
			d.degraded = "bad_format"
		} else if now-f.updatedAt > staleAfter {
			d.degraded = "stale"
			d.nrt = &f
		} else if cfg.dryrun {
			d.degraded = "dryrun"
			d.nrt = &f
			d.shadow = nrtValue(f)
		} else {
			d.nrt = &f
			d.score = (off + rt + nrtValue(f)) / 3
			d.verdict = verdict(d.score)
			d.latency = time.Since(start)
			return d
		}
	}
	return twoTier(d)
}

// hungServer 开一个只接受连接、永不回复字节的本地端口，模拟卡死的 Redis。
func hungServer() (string, func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c // 攥着连接不回复
		}
	}()
	return ln.Addr().String(), func() { _ = ln.Close() }
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func printDecision(title string, d decision) {
	nrtTxt := "-"
	if d.nrt != nil {
		nrtTxt = fmt.Sprintf("%d笔/%d元(updated_at=%d)", d.nrt.count, d.nrt.sum, d.nrt.updatedAt)
	}
	degraded := d.degraded
	if degraded == "" {
		degraded = "none"
	}
	fmt.Printf("%s\n  nrt=%s score=%.3f verdict=%s degraded=%s latency=%.2fms\n",
		title, nrtTxt, d.score, d.verdict, degraded, ms(d.latency))
	if d.degraded == "dryrun" {
		fmt.Printf("  dryrun：只读不参与打分，shadow nrt=%.3f\n", d.shadow)
	}
}

func redisVersion(x *redis) string {
	info, err := x.do("INFO", "server")
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(fmt.Sprint(info), "\r\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	return "unknown"
}

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "Redis 地址")
	readTimeout := flag.Duration("read-timeout", 10*time.Millisecond, "请求内读特征 key 的超时")
	flag.Parse()

	x, err := dial(*addr, 2*time.Second)
	if err != nil {
		fmt.Println("连不上 Redis:", err)
		return
	}
	defer x.close()

	fmt.Printf("=== 环境 ===\nRedis %s @ %s\n\n", redisVersion(x), *addr)
	if _, err := x.do("FLUSHDB"); err != nil {
		fmt.Println("FLUSHDB 失败:", err)
		return
	}

	fmt.Println("=== 可抄：流式聚合（Lua 原子维护 5 分钟事件时间窗口，结果预计算成读）===")
	events := []struct{ ts, amount int }{
		{0, 100}, {60, 200}, {120, 300}, {240, 400}, {300, 500},
		{600, 900}, // 未来事件：不在 [0,300] 窗口里
	}
	for i, e := range events {
		reply, err := x.do("EVAL", luaAggregate, "2",
			"feat:nrt:v2:u1:tx300:z", "feat:nrt:v2:u1:tx300",
			strconv.Itoa(e.ts), strconv.Itoa(e.amount), fmt.Sprintf("e%d", i+1),
			strconv.Itoa(now), strconv.Itoa(windowSec), featureTTL)
		if err != nil {
			fmt.Println("EVAL 失败:", err)
			return
		}
		_ = reply
	}
	feat, err := x.do("GET", "feat:nrt:v2:u1:tx300")
	if err != nil {
		fmt.Println("GET 失败:", err)
		return
	}
	fmt.Printf("消费 6 条事件（5 条在 [0,300] 内 + 1 条 ts=600 未来事件）→ GET feat:nrt:v2:u1:tx300 = %v\n", feat)
	fmt.Printf("  ts=600 的未来事件不在 [0,300] 内，没被算进窗口；结果只存这一份，请求内 GET 即可\n\n")

	cfg := loadConfig(x)
	d := decide(x, cfg, "u1", *readTimeout)
	fmt.Printf("=== 正常决策（三档齐全，用户 u1）===\n")
	printDecision("u1：", d)
	fmt.Println("")

	fmt.Println("=== 失败路径 A：Redis 卡死，读特征 10ms 超时 ===")
	badAddr, stop := hungServer()
	defer stop()
	c1, err := dial(badAddr, *readTimeout)
	if err == nil {
		t0 := time.Now()
		_, e := c1.doTimeout(*readTimeout, "GET", "feat:nrt:v2:u1:tx300")
		fmt.Printf("无降级：耗时 %.1fms，GET 返回错误 → %v（请求失败）\n", ms(time.Since(t0)), e)
		c1.close()
	}
	c2, err := dial(badAddr, *readTimeout)
	if err == nil {
		printDecision("有降级：", decide(c2, cfg, "u1", *readTimeout))
		c2.close()
	}
	fmt.Println("")

	fmt.Println("=== 失败路径 B：新用户特征缺失（key 不存在）===")
	printDecision("u_new：", decide(x, cfg, "u_new", *readTimeout))
	fmt.Printf("  若把 nil 当 0 参与平均：score=%.3f（特征分布被改写，不能这么干）\n\n", (offScore+rtScore+0)/3)

	fmt.Println("=== 失败路径 C：聚合 worker 停了，特征过期（updated_at 落后 now 260 秒 > 30 秒）===")
	if _, err := x.do("SET", "feat:nrt:v2:u_stale:tx300", "5,1500,40", "EX", featureTTL); err != nil {
		fmt.Println("SET 失败:", err)
		return
	}
	printDecision("u_stale：", decide(x, cfg, "u_stale", *readTimeout))
	fmt.Println("")

	fmt.Println("=== 可退 1：cfg:nrt_enabled=0 整档关掉（只走离线+实时两档）===")
	if _, err := x.do("SET", "cfg:nrt_enabled", "0"); err != nil {
		fmt.Println("SET 失败:", err)
		return
	}
	cfg = loadConfig(x)
	printDecision("关闭后 u1：", decide(x, cfg, "u1", *readTimeout))
	if _, err := x.do("SET", "cfg:nrt_enabled", "1"); err != nil {
		fmt.Println("SET 失败:", err)
		return
	}
	cfg = loadConfig(x)
	printDecision("恢复后 u1：", decide(x, cfg, "u1", *readTimeout))
	fmt.Println("")

	fmt.Println("=== 可退 2：cfg:nrt_dryrun=1 只读不参与打分（新特征先灰度观察）===")
	if _, err := x.do("SET", "cfg:nrt_dryrun", "1"); err != nil {
		fmt.Println("SET 失败:", err)
		return
	}
	cfg = loadConfig(x)
	printDecision("dry-run u1：", decide(x, cfg, "u1", *readTimeout))
	if _, err := x.do("SET", "cfg:nrt_dryrun", "0"); err != nil {
		fmt.Println("SET 失败:", err)
		return
	}
	fmt.Printf("\n已恢复：cfg:nrt_enabled=1, cfg:nrt_dryrun=0\n")
}
