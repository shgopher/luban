// 67.5 生产版：Go + Redis 7.4 跑通名单、5 分钟频次、限额、复核工单、幂等与降级。
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

const (
	hardCeiling     = 200000 // 硬上限：任何限额与审批都不能越过
	defaultLimit    = 5000   // 无配置时的最低限额档
	minReviewAmount = 10000  // 复核超时兜底分界：<1万放行补查，≥1万拒绝
	idemTTL         = 24 * time.Hour
)

type Action int

func (a Action) String() string {
	return [...]string{"放行", "二次验证", "人工复核", "拦截"}[a]
}

// 金额 4 档 × 风险 4 档；与原理版是同一张矩阵。
var grid = [4][4]Action{
	{0, 0, 1, 3},
	{0, 1, 2, 3},
	{1, 2, 3, 3},
	{2, 3, 3, 3},
}

type Request struct {
	Order     string
	User      string
	Amount    int
	NewDevice bool
}

type Decision struct {
	Order      string
	Action     Action
	Reason     string
	RiskScore  float64
	RiskBand   string
	Idempotent bool
	DryRun     bool
}

// 5 分钟频次窗口：INCR 与 EXPIRE 写在同一个 Lua 脚本里，Redis 一次执行完，中间不会插入别的命令。
var incrWindow = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('EXPIRE', KEYS[1], ARGV[1]) end
return n
`)

func band(amount int) int {
	switch {
	case amount < 1000:
		return 0
	case amount < 10000:
		return 1
	case amount < 50000:
		return 2
	default:
		return 3
	}
}

func riskBand(score float64) int {
	switch {
	case score < 0.3:
		return 0
	case score < 0.6:
		return 1
	case score < 0.85:
		return 2
	default:
		return 3
	}
}

func riskName(b int) string { return [...]string{"低", "中", "高", "极高"}[b] }

// scoreRisk 是本节可复现的确定性打分：生产里风险分来自 68 章的规则与模型。
// 基础 0.10；新设备 +0.25；5 分钟窗口内每多 1 笔 +0.15（第 1 笔不加）。
func scoreRisk(newDevice bool, count int) float64 {
	s := 0.10
	if newDevice {
		s += 0.25
	}
	if count > 1 {
		s += 0.15 * float64(count-1)
	}
	if s > 1.0 {
		s = 1.0
	}
	return s
}

func run(r *redis.Client, req Request, dry bool) (Decision, error) {
	d := Decision{Order: req.Order, DryRun: dry}

	// 1. 幂等：SET NX 原子地抢占单号；抢不到说明重复提交，返回上次结果。
	if !dry {
		ok, err := r.SetNX(ctx, "fund:idem:"+req.Order, "1", idemTTL).Result()
		if err != nil {
			return d, err
		}
		if !ok {
			prev, err := r.Get(ctx, "fund:deal:"+req.Order).Result()
			if err != nil {
				return d, fmt.Errorf("幂等命中但读不到原结果: %w", err)
			}
			act, reason, _ := strings.Cut(prev, "|")
			n, _ := strconv.Atoi(act)
			d.Action, d.Reason, d.Idempotent = Action(n), reason, true
			return d, nil
		}
	}

	// 2. 名单：确定性事实，命中直接拦截，不再往下算。
	black, err := r.SIsMember(ctx, "fund:blacklist", req.User).Result()
	if err != nil {
		return d, err
	}
	if black {
		d.Action, d.Reason = 3, "名单命中：确定性事实，直接拦截"
		return finalize(r, req, d, dry)
	}

	// 3. 硬上限：先于矩阵，任何限额与审批都绕不过。
	if req.Amount > hardCeiling {
		d.Action = 3
		d.Reason = fmt.Sprintf("金额 %d 超硬上限 %d，绕过限额审批也必须拒", req.Amount, hardCeiling)
		return finalize(r, req, d, dry)
	}

	// 4. 频次窗口：统计 5 分钟内的笔数，算风险分与风险档。
	var count int
	if dry {
		v, _ := r.Get(ctx, "fund:freq:"+req.User).Int()
		count = v + 1
	} else {
		n, err := incrWindow.Run(ctx, r, []string{"fund:freq:" + req.User}, 300).Int()
		if err != nil {
			return d, err
		}
		count = n
	}
	d.RiskScore = scoreRisk(req.NewDevice, count)
	d.RiskBand = riskName(riskBand(d.RiskScore))

	// 5. 矩阵初判。
	a := grid[band(req.Amount)][riskBand(d.RiskScore)]
	reason := fmt.Sprintf("矩阵[金额档%d][风险%s]=%s", band(req.Amount), d.RiskBand, a)

	// 6. 限额：读 Redis 里的用户限额；读不到配置按最低档，不断交易。
	limit := defaultLimit
	raw, err := r.HGet(ctx, "fund:limits", req.User).Result()
	switch {
	case err == nil:
		if v, convErr := strconv.Atoi(raw); convErr == nil {
			limit = v
		}
	case err != redis.Nil:
		return d, err
	default:
		reason += fmt.Sprintf("；无限额配置，按最低档 %d", defaultLimit)
	}
	if req.Amount > limit {
		if a < 2 { // 超限只升一档；复核 / 拦截不动
			a++
			reason += fmt.Sprintf("；超限额 %d → 升档为 %s", limit, a)
		} else {
			reason += fmt.Sprintf("；超限额 %d，但已在人工档，保持 %s", limit, a)
		}
	}
	d.Action, d.Reason = a, reason

	// 7. 人工复核：写工单 + 待办集合，等待人签字或超时兜底。
	if a == 2 && !dry {
		if err := createTicket(r, req, "ops_li", time.Now()); err != nil {
			return d, err
		}
	}
	return finalize(r, req, d, dry)
}

func finalize(r *redis.Client, req Request, d Decision, dry bool) (Decision, error) {
	if dry {
		d.Reason += "（dry-run：未扣频次、未建单、未写审计）"
		return d, nil
	}
	if err := r.Set(ctx, "fund:deal:"+req.Order, fmt.Sprintf("%d|%s", int(d.Action), d.Reason), idemTTL).Err(); err != nil {
		return d, err
	}
	if err := r.XAdd(ctx, &redis.XAddArgs{Stream: "fund:audit", Values: map[string]any{
		"order": d.Order, "user": req.User, "amount": req.Amount,
		"risk": fmt.Sprintf("%.2f", d.RiskScore), "action": d.Action.String(), "reason": d.Reason,
	}}).Err(); err != nil {
		return d, err
	}
	return d, nil
}

func createTicket(r *redis.Client, req Request, creator string, now time.Time) error {
	sla := slaSeconds()
	deadline := now.Add(time.Duration(sla) * time.Second).Unix()
	key := "fund:review:" + req.Order
	if err := r.HSet(ctx, key, map[string]any{
		"order": req.Order, "creator": creator, "amount": req.Amount,
		"deadline": deadline, "status": "pending",
	}).Err(); err != nil {
		return err
	}
	return r.SAdd(ctx, "fund:review:pending", req.Order).Err()
}

func slaSeconds() int {
	if v, err := strconv.Atoi(os.Getenv("REVIEW_SLA_SECONDS")); err == nil && v > 0 {
		return v
	}
	return 2 // 演示环境把 15 分钟压成 2 秒；生产设 REVIEW_SLA_SECONDS=900
}

// approve 模拟人工复核签字：发起人不能复核自己的单（四眼原则）。
func approve(r *redis.Client, order, approver string, now time.Time) (string, error) {
	key := "fund:review:" + order
	t, err := r.HGetAll(ctx, key).Result()
	if err != nil {
		return "", err
	}
	if len(t) == 0 {
		return fmt.Sprintf("工单 %s 不存在", order), nil
	}
	if t["status"] != "pending" {
		return fmt.Sprintf("工单 %s 已是 %s，不再重复处理", order, t["status"]), nil
	}
	if approver == t["creator"] {
		return fmt.Sprintf("拒绝：发起人 %s 与复核人相同（四眼原则），工单保持 pending", approver), nil
	}
	deadline, _ := strconv.ParseInt(t["deadline"], 10, 64)
	if now.Unix() > deadline {
		return fmt.Sprintf("拒绝：工单 %s 已超过截止时间，交给超时兜底", order), nil
	}
	if err := r.HSet(ctx, key, "status", "approved", "approver", approver).Err(); err != nil {
		return "", err
	}
	_ = r.SRem(ctx, "fund:review:pending", order).Err()
	_ = r.XAdd(ctx, &redis.XAddArgs{Stream: "fund:audit", Values: map[string]any{
		"order": order, "action": "放行", "reason": "人工复核通过：" + approver + " 签字",
	}}).Err()
	return fmt.Sprintf("复核通过：%s 由 %s 签字 → 放行", order, approver), nil
}

// resolveTimeouts 扫描待办工单：过期的自动兜底，小额放行补查，大额拒绝。
func resolveTimeouts(r *redis.Client, now time.Time) ([]string, error) {
	ids, err := r.SMembers(ctx, "fund:review:pending").Result()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, order := range ids {
		key := "fund:review:" + order
		t, err := r.HGetAll(ctx, key).Result()
		if err != nil {
			return out, err
		}
		deadline, _ := strconv.ParseInt(t["deadline"], 10, 64)
		if now.Unix() < deadline {
			continue
		}
		amount, _ := strconv.Atoi(t["amount"])
		if amount < minReviewAmount {
			_ = r.HSet(ctx, key, "status", "timeout_pass").Err()
			_ = r.SAdd(ctx, "fund:recheck", order).Err() // 事后补查挂号
			_ = r.XAdd(ctx, &redis.XAddArgs{Stream: "fund:audit", Values: map[string]any{
				"order": order, "action": "放行", "reason": "复核超时且金额 < 1 万：放行 + 事后补查",
			}}).Err()
			out = append(out, fmt.Sprintf("  %s 金额 %d → 放行 + 事后补查挂号（< 1 万）", order, amount))
		} else {
			_ = r.HSet(ctx, key, "status", "timeout_block").Err()
			_ = r.XAdd(ctx, &redis.XAddArgs{Stream: "fund:audit", Values: map[string]any{
				"order": order, "action": "拦截", "reason": "复核超时且金额 ≥ 1 万：拒绝（fail-close）",
			}}).Err()
			out = append(out, fmt.Sprintf("  %s 金额 %d → 拦截（fail-close，≥ 1 万）", order, amount))
		}
		_ = r.SRem(ctx, "fund:review:pending", order).Err()
	}
	return out, nil
}

// degrade 是写进代码里的失败策略：Redis 不可用时按金额分级，不把风险分当成 0。
func degrade(req Request) Decision {
	if req.Amount < minReviewAmount {
		return Decision{Order: req.Order, Action: 0, Reason: "Redis 不可用：降级放行 + 挂号事后补查（< 1 万）"}
	}
	return Decision{Order: req.Order, Action: 3, Reason: "Redis 不可用：大额 fail-close 拒绝（≥ 1 万）"}
}

func clearPrefix(r *redis.Client, prefix string) {
	var cursor uint64
	for {
		keys, next, err := r.Scan(ctx, cursor, prefix+"*", 100).Result()
		if err != nil {
			fmt.Println("清理失败：", err)
			return
		}
		if len(keys) > 0 {
			r.Del(ctx, keys...)
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

type quietLogger struct{}

func (quietLogger) Printf(context.Context, string, ...interface{}) {}

func main() {
	redis.SetLogger(quietLogger{})
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	rdb := redis.NewClient(&redis.Options{
		Addr: addr, DialTimeout: 300 * time.Millisecond,
		ReadTimeout: 300 * time.Millisecond, WriteTimeout: 300 * time.Millisecond,
	})
	defer rdb.Close()

	// 0. 真实组件版本
	info, err := rdb.Info(ctx, "server").Result()
	if err != nil {
		fmt.Println("连不上 Redis：", err)
		fmt.Println("降级策略仍在代码里：小额放行补查，大额 fail-close。")
		return
	}
	ver := regexp.MustCompile(`redis_version:([0-9.]+)`).FindStringSubmatch(info)
	fmt.Printf("Redis %s（Addr=%s）\n", ver[1], addr)

	dryAll := os.Getenv("DRY_RUN") == "1"

	if !dryAll {
		clearPrefix(rdb, "fund:")
		rdb.SAdd(ctx, "fund:blacklist", "u5")
		rdb.HSet(ctx, "fund:limits", map[string]any{
			"u1": 5000, "u2": 5000, "u3": 10000, "u4": 500000,
			"u5": 50000, "u6": 50000, "u7": 50000, "u8": 10000,
		})
		fmt.Println("装载完成：黑名单 1 人（u5）；限额 8 人（u1=5000 u2=5000 u3=10000 u4=500000 u5=50000 u6=50000 u7=50000 u8=10000）")
	}

	// 1. 正常路径：前 5 笔与原理版是同一组输入。
	fmt.Println("\n=== 正常路径：名单 → 硬上限 → 矩阵 → 限额升档 ===")
	normal := []Request{
		{"ord-1001", "u1", 500, false},
		{"ord-1002", "u2", 6000, false},
		{"ord-1003", "u3", 20000, false},
		{"ord-1004", "u4", 300000, false},
		{"ord-1005", "u5", 100, false},
	}
	for _, req := range normal {
		d, err := run(rdb, req, dryAll)
		if err != nil {
			d = degrade(req)
			fmt.Printf("[降级] ")
		}
		if d.RiskBand == "" {
			fmt.Printf("%-9s 用户=%s 金额=%-7d 风险=-         → %-6s | %s\n",
				d.Order, req.User, req.Amount, d.Action, d.Reason)
		} else {
			fmt.Printf("%-9s 用户=%s 金额=%-7d 风险=%.2f(%s) → %-6s | %s\n",
				d.Order, req.User, req.Amount, d.RiskScore, d.RiskBand, d.Action, d.Reason)
		}
	}

	// 2. 人工复核：同人复核被拒（四眼原则），换人签字通过。
	fmt.Println("\n=== 人工复核：四眼原则 ===")
	if msg, err := approve(rdb, "ord-1003", "ops_li", time.Now()); err != nil {
		fmt.Println("复核失败：", err)
	} else {
		fmt.Println("  同人复核：" + msg)
	}
	if msg, err := approve(rdb, "ord-1003", "ops_wang", time.Now()); err != nil {
		fmt.Println("复核失败：", err)
	} else {
		fmt.Println("  换人复核：" + msg)
	}

	// 3. 频次窗口：同一个用户 5 分钟内 6 笔，风险分逐笔升高。
	fmt.Println("\n=== 频次窗口：u6 在 5 分钟内连发 6 笔 600 元 ===")
	for i := 1; i <= 6; i++ {
		req := Request{Order: fmt.Sprintf("ord-200%d", i), User: "u6", Amount: 600}
		d, err := run(rdb, req, dryAll)
		if err != nil {
			fmt.Println("决策失败：", err)
			continue
		}
		fmt.Printf("%-9s 第 %d 笔 风险=%.2f(%s) → %-6s | %s\n",
			d.Order, i, d.RiskScore, d.RiskBand, d.Action, d.Reason)
	}

	// 4. 复核超时兜底：制造两张待超时工单——u7 第 3 笔（6000 元、高风险 → 人工复核）、u8（20000 元、超限升级）。
	fmt.Println("\n=== 复核超时兜底（SLA = 2 秒，演示压缩；生产 900 秒） ===")
	for i := 1; i <= 3; i++ {
		req := Request{Order: fmt.Sprintf("ord-300%d", i), User: "u7", Amount: 6000, NewDevice: true}
		d, err := run(rdb, req, dryAll)
		if err != nil {
			fmt.Println("决策失败：", err)
			continue
		}
		if d.Action == 2 {
			fmt.Printf("  生成复核工单：%s 用户=u7 金额=6000 风险=%.2f(%s)\n", d.Order, d.RiskScore, d.RiskBand)
		}
	}
	d8, err := run(rdb, Request{"ord-4001", "u8", 20000, false}, dryAll)
	if err == nil && d8.Action == 2 {
		fmt.Printf("  生成复核工单：%s 用户=u8 金额=20000 风险=%.2f(%s) | %s\n",
			d8.Order, d8.RiskScore, d8.RiskBand, d8.Reason)
	}
	time.Sleep(time.Duration(slaSeconds())*time.Second + 500*time.Millisecond)
	msgs, err := resolveTimeouts(rdb, time.Now())
	if err != nil {
		fmt.Println("超时兜底失败：", err)
	}
	for _, m := range msgs {
		fmt.Println(m)
	}
	if recheck, err := rdb.SMembers(ctx, "fund:recheck").Result(); err == nil {
		fmt.Printf("  事后补查挂号 fund:recheck = %v\n", recheck)
	}

	// 5. 失败路径一：同一单号重放。
	fmt.Println("\n=== 失败路径一：同一单号 ord-1002 重放（幂等） ===")
	d2, err := run(rdb, Request{"ord-1002", "u2", 6000, false}, dryAll)
	if err == nil {
		fmt.Printf("%-9s 重放 → %-6s [幂等命中] | %s\n", d2.Order, d2.Action, d2.Reason)
	}
	if c, err := rdb.Get(ctx, "fund:freq:u2").Result(); err == nil {
		fmt.Printf("  u2 的 5 分钟频次仍为 %s（重放没有多计一次）\n", c)
	}

	// 6. 失败路径二：Redis 不可用 → 按金额分级降级。
	fmt.Println("\n=== 失败路径二：Redis 不可用（127.0.0.1:6390 无人监听） ===")
	broken := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:6390", DialTimeout: 150 * time.Millisecond,
		ReadTimeout: 150 * time.Millisecond, WriteTimeout: 150 * time.Millisecond, MaxRetries: -1,
	})
	defer broken.Close()
	for _, req := range []Request{{"ord-5001", "u1", 5000, false}, {"ord-5002", "u1", 20000, false}} {
		start := time.Now()
		d, err := run(broken, req, false)
		if err != nil {
			d = degrade(req)
		}
		fmt.Printf("%-9s 金额=%-6d 耗时=%v → %-3s | %s\n",
			d.Order, req.Amount, time.Since(start).Round(time.Millisecond), d.Action, d.Reason)
	}

	// 7. 可退：dry-run 只算不写。
	fmt.Println("\n=== 可退：DRY_RUN 只算不写 ===")
	before, _ := rdb.XLen(ctx, "fund:audit").Result()
	dry, err := run(rdb, Request{"ord-6001", "u1", 500, false}, true)
	if err == nil {
		fmt.Printf("%-9s 金额=500 → %-3s [dry-run] | %s\n", dry.Order, dry.Action, dry.Reason)
	}
	after, _ := rdb.XLen(ctx, "fund:audit").Result()
	fmt.Printf("  审计流 fund:audit 长度：%d → %d（未写入）\n", before, after)
	if c, err := rdb.Get(ctx, "fund:freq:u1").Result(); err == nil {
		fmt.Printf("  u1 的 5 分钟频次仍为 %s（未扣减）\n", c)
	}

	// 8. 审计留痕
	fmt.Println("\n=== 审计留痕 ===")
	n, _ := rdb.XLen(ctx, "fund:audit").Result()
	fmt.Printf("fund:audit 共 %d 条\n", n)
	if xs, err := rdb.XRevRangeN(ctx, "fund:audit", "+", "-", 1).Result(); err == nil && len(xs) > 0 {
		m := xs[0].Values
		fmt.Printf("最后一条：order=%v action=%v reason=%v\n", m["order"], m["action"], m["reason"])
	}
}
