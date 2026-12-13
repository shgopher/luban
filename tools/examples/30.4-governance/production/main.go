// 生产版：从 Redis 7.4.1 读集中治理配置并做漂移检测（纯 Go 标准库 RESP 客户端，无第三方依赖）。
// 用法：go run . -addr 127.0.0.1:56384 -seed
//       go run . -addr 127.0.0.1:56384              # 连真 Redis 读配置并检测
//       go run . -addr 127.0.0.1:1                  # 失败路径①：连不上
//       go run . -addr 127.0.0.1:56384 -case=missing # 失败路径②：配置缺失
//       go run . -addr 127.0.0.1:56384 -case=bad      # 失败路径③：熔断值非法
//       go run . -addr 127.0.0.1:56384 -local-fallback # 可退：Redis 不可用走本地兜底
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
	addr          = flag.String("addr", "127.0.0.1:56384", "Redis 地址（宿主映射端口）")
	doSeed        = flag.Bool("seed", false, "写入基线与服务配置（只写不删）")
	caseName      = flag.String("case", "", "缺失配置：missing；非法熔断：bad")
	localFallback = flag.Bool("local-fallback", false, "Redis 不可用时使用本地兜底基线")
	prefix        = flag.String("prefix", "gov:30.4:", "键前缀（避免覆盖他人数据）")
)

type cfg struct {
	svc           string
	timeoutMs     int
	retries       int
	breakerFailPc int
	maxConcurrent int
}

var defaultServices = []cfg{
	{"order", 1000, 2, 50, 200},
	{"inventory", 30000, 2, 50, 200},
	{"payment", 1000, 5, 50, 200},
	{"pricing", 1000, 2, 0, 200},
	{"notify", 1000, 2, 50, 0},
	{"user", 300, 0, 50, 100},
	{"search", 1000, 2, 50, 200},
	{"report", 1000, 0, 50, 50},
}

// ---------- 极简 RESP 客户端：只用到 PING / HSET / HGETALL ----------
type redisConn struct {
	c *net.Conn
	r *bufio.Reader
}

func dial(addr string) (*redisConn, error) {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	return &redisConn{c: &c, r: bufio.NewReader(c)}, nil
}

func (rc *redisConn) close() { (*rc.c).Close() }

func (rc *redisConn) command(args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := (*rc.c).Write([]byte(b.String())); err != nil {
		return "", err
	}
	return rc.readReply()
}

func (rc *redisConn) readReply() (string, error) {
	line, err := rc.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "-") {
		return "", fmt.Errorf("redis error: %s", line[1:])
	}
	if strings.HasPrefix(line, "+") || strings.HasPrefix(line, ":") {
		return line[1:], nil
	}
	if strings.HasPrefix(line, "$") {
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := rc.r.Read(buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	}
	if strings.HasPrefix(line, "*") {
		n, _ := strconv.Atoi(line[1:])
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			p, err := rc.readReply()
			if err != nil {
				return "", err
			}
			parts = append(parts, p)
		}
		return strings.Join(parts, "\n"), nil
	}
	return line, nil
}

func (rc *redisConn) hset(key string, kv ...string) error {
	args := append([]string{"HSET", key}, kv...)
	_, err := rc.command(args...)
	return err
}

func (rc *redisConn) hgetall(key string) (map[string]string, error) {
	reply, err := rc.command("HGETALL", key)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if reply == "" {
		return out, nil
	}
	lines := strings.Split(reply, "\n")
	for i := 0; i+1 < len(lines); i += 2 {
		out[lines[i]] = lines[i+1]
	}
	return out, nil
}

// ---------- 业务：集中基线 + 漂移检测 ----------
func seedConfigs(rc *redisConn, prefix string) error {
	base := []string{"timeout_ms", "1000", "retries", "2", "breaker_pct", "50", "max_concurrent", "200"}
	if err := rc.hset(prefix+"baseline", base...); err != nil {
		return err
	}
	fmt.Println("seed: wrote", prefix+"baseline", "and", len(defaultServices), "service configs")
	for _, c := range defaultServices {
		err := rc.hset(prefix+"svc:"+c.svc,
			"timeout_ms", strconv.Itoa(c.timeoutMs),
			"retries", strconv.Itoa(c.retries),
			"breaker_pct", strconv.Itoa(c.breakerFailPc),
			"max_concurrent", strconv.Itoa(c.maxConcurrent))
		if err != nil {
			return err
		}
	}
	return nil
}

func toInt(m map[string]string, key string, fallback int) (int, bool) {
	s, ok := m[key]
	if !ok {
		return fallback, false
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback, false
	}
	return v, true
}

func main() {
	flag.Parse()
	rc, err := dial(*addr)
	if err != nil {
		if *localFallback {
			fmt.Printf("redis %s 不可用（%v）；使用本地兜底基线 timeout=1000ms retries=2 breaker=50%%\n", *addr, err)
			fmt.Println("兜底模式：只保证请求不被无限等待拖死，漂移检测暂不执行（等 Redis 恢复）")
			return
		}
		fmt.Fprintf(os.Stderr, "FATAL: 连不上 Redis %s：%v\n  ——治理组件不能是调用链上的同步依赖：要么加本地缓存，要么在启动期失败而不是每次调用都失败。\n", *addr, err)
		os.Exit(1)
	}
	defer rc.close()

	if pong, err := rc.command("PING"); err != nil || pong != "PONG" {
		fmt.Fprintf(os.Stderr, "FATAL: PING 失败：%v / %q\n", err, pong)
		os.Exit(1)
	}

	if *doSeed {
		if err := seedConfigs(rc, *prefix); err != nil {
			fmt.Fprintln(os.Stderr, "FATAL seed:", err)
			os.Exit(1)
		}
		return
	}

	baseMap, err := rc.hgetall(*prefix + "baseline")
	if err != nil {
		fmt.Fprintln(os.Stderr, "FATAL:", err)
		os.Exit(1)
	}
	if len(baseMap) == 0 {
		fmt.Printf("FATAL: 基线 %sbaseline 不存在——必须先 -seed，或让配置中心在部署时写入。\n", *prefix)
		os.Exit(2)
	}
	bt, _ := toInt(baseMap, "timeout_ms", 1000)
	br, _ := toInt(baseMap, "retries", 2)
	bb, _ := toInt(baseMap, "breaker_pct", 50)
	bm, _ := toInt(baseMap, "max_concurrent", 200)

	fmt.Printf("=== 治理配置漂移（集中基线来自 Redis %s，prefix=%s）===\n", *addr, *prefix)
	fmt.Printf("baseline: timeout=%dms retries=%d breaker=%d%% maxConcurrent=%d\n", bt, br, bb, bm)
	fmt.Printf("%-10s %-12s %-10s %-10s %-4s %s\n", "服务", "参数", "实际", "基线", "级别", "影响")

	svcNames := make([]string, 0, len(defaultServices))
	for _, c := range defaultServices {
		svcNames = append(svcNames, c.svc)
	}
	sort.Strings(svcNames)

	drift, high := 0, 0
	report := func(svc, param, actual, baseV, level, impact string) {
		drift++
		if level == "高" {
			high++
		}
		fmt.Printf("%-10s %-12s %-10s %-10s %-4s %s\n", svc, param, actual, baseV, level, impact)
	}

	for _, svc := range svcNames {
		key := *prefix + "svc:" + svc
		m, err := rc.hgetall(key)
		if err != nil {
			fmt.Fprintln(os.Stderr, "FATAL:", err)
			os.Exit(1)
		}
		if *caseName == "missing" && svc == "inventory" {
			m = map[string]string{}
		}
		if len(m) == 0 {
			fmt.Printf("%-10s %s\n", svc, "配置缺失：用基线兜底，但这是配置漂移的入口，告警")
			drift++
			continue
		}
		t, _ := toInt(m, "timeout_ms", bt)
		r, _ := toInt(m, "retries", br)
		b, _ := toInt(m, "breaker_pct", bb)
		mc, _ := toInt(m, "max_concurrent", bm)
		if *caseName == "bad" && svc == "pricing" {
			b = 200 // 百分比超过 100，非法
		}
		if t > bt*5 {
			report(svc, "timeout", fmt.Sprintf("%dms", t), fmt.Sprintf("%dms", bt), "高", fmt.Sprintf("慢依赖占住调用方连接 %d 秒", t/1000))
		} else if t < bt/2 {
			report(svc, "timeout", fmt.Sprintf("%dms", t), fmt.Sprintf("%dms", bt), "中", "低于下游 P99，正常抖动会被判失败并触发重试")
		}
		if r > br {
			level := "中"
			if r >= 5 {
				level = "高"
			}
			report(svc, "retries", strconv.Itoa(r), strconv.Itoa(br), level, "重试是乘法，会与下游叠加放大")
		} else if r < br {
			report(svc, "retries", strconv.Itoa(r), strconv.Itoa(br), "低", "偶发抖动直接暴露给用户（可接受，需确认）")
		}
		if b <= 0 || b > 100 {
			report(svc, "breaker", fmt.Sprintf("%d%%", b), fmt.Sprintf("%d%%", bb), "高", "熔断阈值必须是 1..100 的百分比，否则熔断形同虚设")
		}
		if mc == 0 {
			report(svc, "maxConcurrent", "不限制", strconv.Itoa(bm), "高", "没有背压，慢依赖会吃光线程与连接")
		}
	}
	fmt.Printf("\n共 %d 处偏离基线，其中 %d 处为高优先级\n", drift, high)
}
