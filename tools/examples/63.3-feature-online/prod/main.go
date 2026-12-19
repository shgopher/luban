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
// 一个够用就好的 Redis 客户端：只用 Go 标准库，直接说 Redis 的 RESP 文本协议。
// 生产上请换成熟的客户端库（比如 go-redis），这里是为了让读者不装依赖也能跑。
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

// do 发出一条命令并读回一个回复。回复可能是 +OK、:整数、$字符串（nil 表示 key 不存在）或 *数组。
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
			return nil, nil // nil bulk：这个 key 不存在（和空字符串 "" 是两回事）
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
// 特征数据：30 个在线 KV 特征，两套版本 v1 / v2，用指针 cfg:feature_version 切换。
// ---------------------------------------------------------------------------

const (
	cfgKey     = "cfg:feature_version"
	featureCnt = 30
	defaultVal = 0.20 // 离线训练用的缺失填充值（训练集均值），线上必须用同一个
	ttlSeconds = "3600"
)

func featureKeys(ver string) []string {
	keys := make([]string, 0, featureCnt)
	for i := 0; i < featureCnt; i++ {
		keys = append(keys, fmt.Sprintf("feat:%s:u1:f%02d", ver, i+1))
	}
	return keys
}

// value 是第 i 个特征的取值：v1 均值 0.195，v2 均值 0.245。
func value(ver string, i int) float64 {
	base := 0.05
	if ver == "v2" {
		base = 0.10
	}
	return base + 0.01*float64(i)
}

func seed(x *redis) error {
	if _, err := x.do("FLUSHDB"); err != nil {
		return err
	}
	for _, ver := range []string{"v1", "v2"} {
		for i, k := range featureKeys(ver) {
			v := strconv.FormatFloat(value(ver, i), 'f', 2, 64)
			if _, err := x.do("SET", k, v, "EX", ttlSeconds); err != nil {
				return err
			}
		}
	}
	_, err := x.do("SET", cfgKey, "v2")
	return err
}

func currentVersion(x *redis) (string, error) {
	v, err := x.do("GET", cfgKey)
	if err != nil {
		return "", err
	}
	if v == nil {
		return "", errors.New("cfg:feature_version 不存在")
	}
	return v.(string), nil
}

// summarize 统计一批特征：命中数、把 nil 当 0 的均值、把 nil 按默认值填的均值。
func summarize(vals []any) (hit int, avgAsZero, avgFilled float64) {
	sumZero, sumFilled := 0.0, 0.0
	for _, v := range vals {
		if v == nil {
			sumFilled += defaultVal
			continue
		}
		hit++
		f, _ := strconv.ParseFloat(v.(string), 64)
		sumZero += f
		sumFilled += f
	}
	n := float64(len(vals))
	return hit, sumZero / n, sumFilled / n
}

func get30(x *redis, keys []string) (vals []any, elapsed time.Duration, err error) {
	start := time.Now()
	for _, k := range keys {
		v, e := x.do("GET", k)
		if e != nil {
			return nil, 0, e
		}
		vals = append(vals, v)
	}
	return vals, time.Since(start), nil
}

func mget30(x *redis, keys []string, timeout time.Duration) ([]any, time.Duration, error) {
	args := append([]string{"MGET"}, keys...)
	start := time.Now()
	reply, err := x.doTimeout(timeout, args...)
	if err != nil {
		return nil, time.Since(start), err
	}
	arr, ok := reply.([]any)
	if !ok {
		return nil, time.Since(start), fmt.Errorf("MGET 回复不是数组: %T", reply)
	}
	return arr, time.Since(start), nil
}

// hungServer 开一个“只接受连接、永不回复”的本地端口，模拟卡死的 Redis。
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
			_ = c // 攥着连接不松手，也不回字节
		}
	}()
	return ln.Addr().String(), func() { _ = ln.Close() }
}

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "Redis 地址")
	mode := flag.String("mode", "all", "all | seed | verify | timeout | missing | rollback")
	flag.Parse()

	x, err := dial(*addr, 2*time.Second)
	if err != nil {
		fmt.Println("连不上 Redis:", err)
		return
	}
	defer x.close()

	info, _ := x.do("INFO", "server")
	ver := "unknown"
	for _, line := range strings.Split(fmt.Sprint(info), "\r\n") {
		if strings.HasPrefix(line, "redis_version:") {
			ver = strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	fmt.Printf("=== 环境 ===\nRedis %s @ %s\n\n", ver, *addr)

	if *mode == "all" || *mode == "seed" {
		if err := seed(x); err != nil {
			fmt.Println("seed 失败:", err)
			return
		}
		fmt.Println("=== 可抄：写入 v1 / v2 两套特征与版本指针 ===")
		fmt.Printf("FLUSHDB → SET feat:{v1,v2}:u1:f01..f30（各 30 个，EX %s）→ SET %s v2\n", ttlSeconds, cfgKey)
		fmt.Printf("DBSIZE = %v\n\n", mustInt(x.do("DBSIZE")))
	}
	if *mode == "seed" {
		return
	}

	cur, err := currentVersion(x)
	if err != nil {
		fmt.Println("读版本指针失败:", err)
		return
	}
	keys := featureKeys(cur)

	if *mode == "all" || *mode == "verify" {
		fmt.Println("=== 可验：30 次 GET vs 1 次 MGET ===")
		vals, dSingle, err := get30(x, keys)
		if err != nil {
			fmt.Println("GET 失败:", err)
			return
		}
		hit, avg, _ := summarize(vals)
		fmt.Printf("30 次 GET ：命中 %d/30，耗时 %.3fms，均值 %.3f\n", hit, float64(dSingle.Microseconds())/1000, avg)

		vals, dMget, err := mget30(x, keys, 2*time.Second)
		if err != nil {
			fmt.Println("MGET 失败:", err)
			return
		}
		hit, avg, filled := summarize(vals)
		fmt.Printf("1 次 MGET ：命中 %d/30，耗时 %.3fms，均值 %.3f（默认填充口径 %.3f）\n", hit, float64(dMget.Microseconds())/1000, avg, filled)
		fmt.Printf("版本指针 %s = %s\n\n", cfgKey, cur)
	}

	if *mode == "all" || *mode == "timeout" {
		fmt.Println("=== 失败路径 A：Redis 卡死，取特征超时 30ms ===")
		base := int64(245) // 内存里最后一份快照：均值 0.245（毫秒级兜底，不访问 Redis）
		badAddr, stop := hungServer()
		defer stop()

		// 无降级：超时就报错，请求失败
		c1, err := dial(badAddr, 30*time.Millisecond)
		if err == nil {
			_, d, e := mget30(c1, keys, 30*time.Millisecond)
			fmt.Printf("无降级：耗时 %.1fms，MGET 返回错误 → %v\n", float64(d.Microseconds())/1000, e)
			c1.close()
		} else {
			fmt.Println("无降级：dial 失败", err)
		}

		// 有降级：超时后用内存快照，请求照常返回
		c2, err := dial(badAddr, 30*time.Millisecond)
		if err == nil {
			_, d, e := mget30(c2, keys, 30*time.Millisecond)
			if e != nil {
				fmt.Printf("有降级：耗时 %.1fms，Redis 错误被吃掉，返回内存快照 avg=%.3f degraded=true → 请求成功\n",
					float64(d.Microseconds())/1000, float64(base)/1000)
			} else {
				fmt.Println("有降级：意外成功")
			}
			c2.close()
		}
		fmt.Println("")
	}

	if *mode == "all" || *mode == "missing" {
		fmt.Println("=== 失败路径 B：12 个 key 缺失，nil 被当成 0 ===")
		_, avgBase, _ := summarize(mustArr(mget30(x, keys, 2*time.Second)))
		for _, k := range keys[:12] {
			if _, err := x.do("DEL", k); err != nil {
				fmt.Println("DEL 失败:", err)
				return
			}
		}
		vals, _, err := mget30(x, keys, 2*time.Second)
		if err != nil {
			fmt.Println("MGET 失败:", err)
			return
		}
		hit, avgZero, avgFilled := summarize(vals)
		fmt.Printf("基线（v2 全量）：命中 30/30，均值 %.3f\n", avgBase)
		fmt.Printf("DEL 掉 f01..f12 后 MGET：命中 %d/30\n", hit)
		fmt.Printf("把 nil 当 0      ：均值 %.3f（相对基线 %+.1f%%）\n", avgZero, (avgZero-avgBase)/avgBase*100)
		fmt.Printf("按离线口径填 %.2f：均值 %.3f（相对基线 %+.1f%%）\n\n", defaultVal, avgFilled, (avgFilled-avgBase)/avgBase*100)
	}

	if *mode == "all" || *mode == "rollback" {
		fmt.Println("=== 可退：版本指针切回 v1 ===")
		before, _ := currentVersion(x)
		if _, err := x.do("SET", cfgKey, "v1"); err != nil {
			fmt.Println("SET 失败:", err)
			return
		}
		after, _ := currentVersion(x)
		vals, _, err := mget30(x, featureKeys(after), 2*time.Second)
		if err != nil {
			fmt.Println("MGET 失败:", err)
			return
		}
		hit, avg, _ := summarize(vals)
		fmt.Printf("版本指针 %s → %s；v1 特征命中 %d/30，均值 %.3f\n", before, after, hit, avg)

		// 恢复现场：切回 v2 并重写被 DEL 的 12 个 key
		if _, err := x.do("SET", cfgKey, "v2"); err != nil {
			fmt.Println("恢复失败:", err)
			return
		}
		for i, k := range featureKeys("v2")[:12] {
			v := strconv.FormatFloat(value("v2", i), 'f', 2, 64)
			_, _ = x.do("SET", k, v, "EX", ttlSeconds)
		}
		restored, _, _ := mget30(x, featureKeys("v2"), 2*time.Second)
		hit2, avg2, _ := summarize(restored)
		fmt.Printf("切回 %s 并补回 12 个 key：命中 %d/30，均值 %.3f\n", mustStr(x.do("GET", cfgKey)), hit2, avg2)
	}
}

func mustInt(v any, err error) int {
	if err != nil {
		return -1
	}
	n, _ := strconv.Atoi(fmt.Sprint(v))
	return n
}

func mustStr(v any, err error) string {
	if err != nil {
		return ""
	}
	return fmt.Sprint(v)
}

func mustArr(v []any, _ time.Duration, err error) []any {
	if err != nil {
		return nil
	}
	return v
}
