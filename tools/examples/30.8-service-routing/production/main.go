// 生产版：从 Redis 7.4.1 读路由规则（配置中心），对候选节点做过滤（纯 Go 标准库 RESP 客户端，无第三方依赖）。
// 对应 30.8「规则从哪来：三种来源与优先级」与「可退」。
// 跑法（host 映射端口 56388）：
//   go run . -addr 127.0.0.1:56388 -seed              # 只写入规则（键前缀 route:30.8:）
//   go run . -addr 127.0.0.1:56388                    # 读规则并路由，打印每个消费者的候选节点
//   go run . -addr 127.0.0.1:56388 -hot               # 读一次 -> 改规则 -> 再读一次，展示秒级热加载
//   go run . -addr 127.0.0.1:1                        # 失败路径①：连不上配置中心
//   go run . -addr 127.0.0.1:56388 -case=empty-right   # 失败路径②：规则右侧为空 -> 全禁
//   go run . -addr 127.0.0.1:56388 -case=missing       # 失败路径③：规则缺失
//   go run . -addr 127.0.0.1:1 -local-fallback         # 可退：配置中心不可用走本地兜底规则
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"path"
	"strconv"
	"strings"
	"time"
)

var (
	addr      = flag.String("addr", "127.0.0.1:56388", "Redis 地址（宿主映射端口）")
	seed      = flag.Bool("seed", false, "写入默认路由规则（只写不删）")
	hot       = flag.Bool("hot", false, "演示热加载：读一次 -> 改规则 -> 再读一次")
	caseName  = flag.String("case", "", "empty-right：空右侧全禁；missing：规则缺失")
	localFb   = flag.Bool("local-fallback", false, "配置中心不可用时使用本地兜底规则")
	keyPrefix = flag.String("prefix", "route:30.8:", "键前缀（避免覆盖他人数据）")
)

const defaultRules = "host = 172.22.3.* => host = 172.22.3.*\nmethod = get*,find*,is* => role = read"
const hotRules = "host = 172.22.3.10 => host != 172.22.3.91\nmethod != get*,find*,is* => role = write"

// ---------- 极简 RESP 客户端：只用到 PING / SET / GET ----------
type redisConn struct {
	c *net.Conn
	r *bufio.Reader
}

func dial(a string) (*redisConn, error) {
	c, err := net.DialTimeout("tcp", a, 2*time.Second)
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
		return "", fmt.Errorf("redis: %s", line[1:])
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
	return line, nil
}

func (rc *redisConn) get(k string) (string, error) { return rc.command("GET", k) }
func (rc *redisConn) set(k, v string) error {
	_, err := rc.command("SET", k, v)
	return err
}

// ---------- 路由过滤（与原理版同一套语义） ----------
type node map[string]string

var providers = []node{
	{"host": "172.22.3.91", "role": "read"},
	{"host": "172.22.3.92", "role": "read"},
	{"host": "172.22.3.94", "role": "read"},
	{"host": "172.22.3.97", "role": "write"},
	{"host": "10.20.153.10", "role": "read"},
}

var consumers = []node{
	{"host": "172.22.3.10", "method": "getUser", "name": "bj-web"},
	{"host": "10.20.153.10", "method": "createOrder", "name": "out-api"},
}

func match(expr string, n node) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	neg := strings.Contains(expr, "!=")
	parts := strings.SplitN(expr, "=", 2)
	key := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(parts[0]), "!"))
	val, ok := n[key]
	if !ok {
		return false
	}
	hit := false
	for _, p := range strings.Split(parts[1], ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if m, _ := path.Match(p, val); m {
			hit = true
			break
		}
	}
	if neg {
		return !hit
	}
	return hit
}

func applyRule(cur []node, rule string, consumer node) []node {
	halves := strings.SplitN(rule, "=>", 2)
	cond, filt := halves[0], ""
	if len(halves) > 1 {
		filt = halves[1]
	}
	if strings.TrimSpace(cond) != "" && !match(cond, consumer) {
		return cur
	}
	if strings.TrimSpace(filt) == "" {
		return []node{}
	}
	out := []node{}
	for _, p := range cur {
		if match(filt, p) {
			out = append(out, p)
		}
	}
	return out
}

func hosts(ns []node) string {
	if len(ns) == 0 {
		return "空（no provider available）"
	}
	h := make([]string, 0, len(ns))
	for _, n := range ns {
		h = append(h, n["host"])
	}
	return "[" + strings.Join(h, ", ") + "]"
}

func show(label, rules string) {
	fmt.Printf("-- %s --\n", label)
	fmt.Printf("规则：%s\n", strings.ReplaceAll(strings.TrimSpace(rules), "\n", " | "))
	for _, c := range consumers {
		cur := providers
		for _, r := range strings.Split(rules, "\n") {
			if strings.TrimSpace(r) == "" {
				continue
			}
			cur = applyRule(cur, r, c)
		}
		fmt.Printf("  %-8s -> %s\n", c["name"], hosts(cur))
	}
}

func mustDial() *redisConn {
	rc, err := dial(*addr)
	if err != nil {
		if *localFb {
			fmt.Printf("配置中心不可用（%v），走本地兜底规则\n", err)
			return nil
		}
		fmt.Printf("连不上配置中心：%v\n", err)
		return nil
	}
	return rc
}

func main() {
	flag.Parse()
	rc := mustDial()
	if rc == nil {
		if !*localFb {
			return
		}
	} else {
		defer rc.close()
		if _, err := rc.command("PING"); err != nil {
			fmt.Printf("PING 失败：%v\n", err)
			return
		}
		key := *keyPrefix + "rules"
		switch {
		case *seed:
			_ = rc.set(key, defaultRules)
			fmt.Printf("已写入 %s（默认规则，%d 字节）\n", key, len(defaultRules))
			return
		case *caseName == "empty-right":
			bad := "host = 172.22.3.10 =>"
			_ = rc.set(key, bad)
			val, _ := rc.get(key)
			show("空右侧规则（全禁）", val)
			return
		case *caseName == "missing":
			val, err := rc.get(*keyPrefix + "no-such-rule")
			if err != nil || val == "" {
				fmt.Printf("规则缺失：GET %sno-such-rule -> 空（%v）\n", *keyPrefix, err)
				fmt.Println("降级：视为无规则，退化为纯 LB（不过滤候选集合）")
				for _, c := range consumers {
					fmt.Printf("  %-8s -> %s\n", c["name"], hosts(providers))
				}
				return
			}
		case *hot:
			val, _ := rc.get(key)
			show("第 1 次读取（默认规则）", val)
			_ = rc.set(key, hotRules)
			val2, _ := rc.get(key)
			show("改规则后第 2 次读取（秒级生效）", val2)
			return
		default:
			val, err := rc.get(key)
			if err != nil || val == "" {
				fmt.Printf("GET %s -> 空（%v）\n", key, err)
				fmt.Println("降级：视为无规则，退化为纯 LB")
				for _, c := range consumers {
					fmt.Printf("  %-8s -> %s\n", c["name"], hosts(providers))
				}
				return
			}
			show("配置中心规则", val)
			return
		}
	}
	if *localFb {
		show("本地兜底", defaultRules)
	}
}
