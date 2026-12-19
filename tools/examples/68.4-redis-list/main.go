// 68.4 生产版：用 Redis 存名单（带 TTL 与证据）并做画像圈选（校验口径与更新时间）。
// 为了复制即可运行，这里只用 Go 标准库写一个最小 RESP 客户端，不依赖第三方库。
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	blackPrefix = "demo:risk:list:black:"
	whitePrefix = "demo:risk:list:white:"
	greyPrefix  = "demo:risk:list:grey:"

	blackKey     = blackPrefix + "user:u1001"
	whiteKey     = whitePrefix + "user:u2001"
	greyIPKey    = greyPrefix + "ip-10.0.0.7"
	greyShortKey = greyPrefix + "ip-10.0.0.8"
	badKey       = blackPrefix + "user:u9999"
	auditKey     = "demo:risk:audit"
)

// ---------- 最小 RESP 客户端（只实现本示例用到的命令） ----------

type redisConn struct {
	conn net.Conn
	rd   *bufio.Reader
}

func dial(addr string, timeout time.Duration) (*redisConn, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return &redisConn{conn: conn, rd: bufio.NewReader(conn)}, nil
}

func (c *redisConn) Close() { c.conn.Close() }

func (c *redisConn) do(args ...string) (any, error) {
	c.conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.conn.Write([]byte(b.String())); err != nil {
		return nil, err
	}
	return c.read()
}

func (c *redisConn) read() (any, error) {
	line, err := c.rd.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, errors.New("empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, errors.New(line[1:])
	case ':':
		return strconv.Atoi(line[1:])
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.rd, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil
		}
		out := make([]any, n)
		for i := range out {
			if out[i], err = c.read(); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown reply: %q", line)
}

func must(c *redisConn, args ...string) any {
	v, err := c.do(args...)
	if err != nil {
		panic(err)
	}
	return v
}

func get(c *redisConn, key string) any { return must(c, "GET", key) }

func pttl(c *redisConn, key string) int {
	n, _ := must(c, "PTTL", key).(int)
	return n
}

// ---------- 快照兜底：Redis 不可达时用本地只读快照 ----------

type snapshot struct {
	At    string            `json:"at"`
	Lists map[string]string `json:"lists"`
}

func loadSnapshot(path string) snapshot {
	var s snapshot
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读不到快照 %s：%v\n", path, err)
		return s
	}
	if err := json.Unmarshal(b, &s); err != nil {
		fmt.Fprintf(os.Stderr, "快照格式错误：%v\n", err)
	}
	return s
}

// ---------- 名单匹配：黑 > 白 > 灰 > 规则 ----------

type req struct{ user, device, ip string }

func lookup(c *redisConn, key string) (bool, error) {
	if c == nil {
		return false, errors.New("redis 不可用")
	}
	v, err := c.do("GET", key)
	if err != nil {
		return false, err
	}
	return v != nil, nil
}

func match(c *redisConn, snap snapshot, r req) (action, source string) {
	hit := func(keys ...string) bool {
		for _, k := range keys {
			ok, err := lookup(c, k)
			if err != nil {
				source = "快照兜底"
				return snap.Lists[k] != ""
			}
			source = "Redis"
			if ok {
				return true
			}
		}
		return false
	}
	switch {
	case hit(blackPrefix+"user:"+r.user, blackPrefix+"device:"+r.device):
		return "命中黑名单 → 直接拒绝", source
	case hit(whitePrefix + "user:" + r.user):
		return "命中白名单 → 放行（跳过后续规则）", source
	case hit(greyPrefix + r.ip):
		return "命中灰名单 → 降额或加验证", source
	default:
		return "未命中名单 → 进入规则引擎", source
	}
}

func audit(c *redisConn, op, key, by, evidence string) {
	rec := fmt.Sprintf(`{"op":"%s","key":"%s","by":"%s","evidence":"%s","at":"2026-12-18"}`,
		op, key, by, evidence)
	must(c, "LPUSH", auditKey, rec)
}

func seed(c *redisConn) {
	must(c, "SET", blackKey, `{"evidence":"order=O-1001","by":"ops"}`, "EX", strconv.Itoa(90*86400))
	audit(c, "add", blackKey, "ops", "order=O-1001")
	must(c, "SET", whiteKey, `{"evidence":"merchant=M-88","by":"ops"}`, "EX", strconv.Itoa(30*86400))
	audit(c, "add", whiteKey, "ops", "merchant=M-88")
	must(c, "SET", greyIPKey, `{"evidence":"rule=R12","by":"model"}`, "EX", strconv.Itoa(7*86400))
	audit(c, "add", greyIPKey, "model", "rule=R12")
	must(c, "SET", greyShortKey, `{"evidence":"rule=R12","by":"model"}`, "PX", "1500")

	must(c, "HSET", "demo:profile:u1001", "tier", "high", "tier_scope", "v2", "tier_updated", "2026-12-18")
	must(c, "HSET", "demo:profile:u2002", "tier", "high", "tier_scope", "v1", "tier_updated", "2026-09-01")
	must(c, "HSET", "demo:profile:u3003", "tier", "high", "tier_scope", "v2", "tier_updated", "2026-12-18")
	must(c, "SADD", "demo:profile:users", "u1001", "u2002", "u3003")
}

// ---------- 画像圈选：口径 + 更新时间双校验 ----------

func toStrings(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func circle(c *redisConn, now time.Time, wantTier, wantScope string, maxAge time.Duration) []string {
	users := toStrings(must(c, "SMEMBERS", "demo:profile:users"))
	sort.Strings(users)
	var kept []string
	for _, u := range users {
		fields := toStrings(must(c, "HGETALL", "demo:profile:"+u))
		m := map[string]string{}
		for i := 0; i+1 < len(fields); i += 2 {
			m[fields[i]] = fields[i+1]
		}
		updated, _ := time.ParseInLocation("2006-01-02", m["tier_updated"], now.Location())
		ageDays := int(now.Sub(updated).Hours() / 24)
		var reasons []string
		if m["tier"] != wantTier {
			reasons = append(reasons, "tier 不匹配")
		}
		if m["tier_scope"] != wantScope {
			reasons = append(reasons, fmt.Sprintf("口径 %s ≠ %s", m["tier_scope"], wantScope))
		}
		if ageDays > int(maxAge.Hours()/24) {
			reasons = append(reasons, fmt.Sprintf("标签已过期 %d 天", ageDays))
		}
		if len(reasons) > 0 {
			fmt.Printf("  %s 排除：%s\n", u, strings.Join(reasons, "，"))
			continue
		}
		fmt.Printf("  %s 命中（tier=%s scope=%s updated=%s）→ 圈入\n", u, m["tier"], m["tier_scope"], m["tier_updated"])
		kept = append(kept, u)
	}
	return kept
}

func printDecision(tag string, c *redisConn, snap snapshot, r req, dryRun bool) {
	action, source := match(c, snap, r)
	extra := "来源：" + source
	if dryRun && strings.Contains(action, "拒绝") {
		extra = "DRY_RUN：只记录不拦截，实际放行"
	}
	fmt.Printf("%s %s/%s/%s → %s（%s）\n", tag, r.user, r.device, r.ip, action, extra)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	dryRun := os.Getenv("DRY_RUN") == "1"
	snap := loadSnapshot(env("SNAPSHOT_FILE", "snapshot.json"))
	addr := env("REDIS_ADDR", "127.0.0.1:6379")
	c, err := dial(addr, 300*time.Millisecond)
	if err != nil {
		fmt.Printf("回源失败：%v → 降级到本地快照（%s）\n", err, snap.At)
		fmt.Println("决策（只读快照，不写 Redis）：")
		printDecision("  ", c, snap, req{"u1001", "dev-1234", "ip-10.0.0.7"}, false)
		printDecision("  ", c, snap, req{"u2001", "dev-5678", "ip-10.0.0.7"}, false)
		printDecision("  ", c, snap, req{"u3003", "dev-9abc", "ip-10.0.0.7"}, false)
		printDecision("  ", c, snap, req{"u3003", "dev-9abc", "ip-10.0.0.99"}, false)
		return
	}
	defer c.Close()
	if dryRun {
		fmt.Println("== DRY_RUN=1：只打印判定，不真正拦截 ==")
	}
	seed(c)

	fmt.Println("== 1. 名单写入与有效期（PTTL 单位毫秒：正数=剩余时间，-2=已不存在）==")
	fmt.Printf("黑名单 u1001：证据=%s，PTTL=%d ms\n", get(c, blackKey), pttl(c, blackKey))
	fmt.Printf("白名单 u2001：证据=%s，PTTL=%d ms\n", get(c, whiteKey), pttl(c, whiteKey))
	fmt.Printf("灰名单 ip-10.0.0.7：证据=%s，PTTL=%d ms\n", get(c, greyIPKey), pttl(c, greyIPKey))
	fmt.Printf("灰名单 ip-10.0.0.8：证据=%s，PTTL=%d ms（1.5 秒后过期）\n", get(c, greyShortKey), pttl(c, greyShortKey))

	fmt.Println("\n== 2. 名单匹配：优先级 黑 > 白 > 灰 > 规则 ==")
	printDecision("1)", c, snap, req{"u1001", "dev-1234", "ip-10.0.0.7"}, dryRun)
	printDecision("2)", c, snap, req{"u2001", "dev-5678", "ip-10.0.0.7"}, dryRun)
	printDecision("3)", c, snap, req{"u3003", "dev-9abc", "ip-10.0.0.7"}, dryRun)
	printDecision("4)", c, snap, req{"u3003", "dev-9abc", "ip-10.0.0.8"}, dryRun)

	fmt.Println("\n== 3. 灰名单到期自动退场（不靠人工删）==")
	time.Sleep(1600 * time.Millisecond)
	printDecision("1.6 秒后：", c, snap, req{"u3003", "dev-9abc", "ip-10.0.0.8"}, dryRun)
	fmt.Printf("  PTTL(%s) = %d，GET = %v\n", greyShortKey, pttl(c, greyShortKey), get(c, greyShortKey))

	fmt.Println("\n== 4. 误加名单的撤销（DEL + 审计）==")
	printDecision("撤销前：", c, snap, req{"u9999", "dev-0001", "ip-10.0.0.99"}, dryRun)
	must(c, "SET", badKey, `{"evidence":"误报工单 T-77","by":"ops"}`, "EX", strconv.Itoa(90*86400))
	audit(c, "add", badKey, "ops", "误报工单 T-77")
	printDecision("误加后：", c, snap, req{"u9999", "dev-0001", "ip-10.0.0.99"}, dryRun)
	del, _ := must(c, "DEL", badKey).(int)
	audit(c, "del", badKey, "ops", "误报工单 T-77")
	fmt.Printf("DEL %s = %d，并写入删除审计\n", badKey, del)
	printDecision("撤销后：", c, snap, req{"u9999", "dev-0001", "ip-10.0.0.99"}, dryRun)

	fmt.Println("\n== 5. 画像圈选（tier=high，口径=v2，90 天内更新）==")
	kept := circle(c, now, "high", "v2", 90*24*time.Hour)
	fmt.Printf("圈入 %d 人：%s\n", len(kept), strings.Join(kept, ","))

	fmt.Println("\n== 6. 审计日志（最近 3 条，最新在前）==")
	for _, rec := range toStrings(must(c, "LRANGE", auditKey, "0", "2")) {
		fmt.Println(" ", rec)
	}
}