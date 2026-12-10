// 49.6 风险登录与设备指纹：生产版
//
// 真实组件：Redis 8.10.2（热态：可信设备、指纹索引、失败计数、开关）
//
//	PostgreSQL 16.16（冷态：登录事件、规则权重、变更审计）
//
// 客户端：go-redis v9.7.0、pgx v5.7.2
//
// 分工只有一句话：Redis 回答"这次该不该拦"，PostgreSQL 回答"上次为什么拦得不合适"。
//
// 跑法见 README.md；单跑：go run . -mode demo
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// ---------------- 规则 ----------------

// ruleSet 是打分的唯一实现：在线判定和离线回测都调它。
// 权重存在 PostgreSQL 的 risk_rule 表里，改权重不用发版，改完自动写审计。
type ruleSet struct {
	w       map[string]float64
	enabled map[string]bool
}

func (rs ruleSet) score(sig map[string]bool) int {
	z := rs.w["intercept"]
	for name, w := range rs.w {
		if name == "intercept" || !rs.enabled[name] {
			continue
		}
		if sig[name] {
			z += w
		}
	}
	return int(math.Round(100 / (1 + math.Exp(-z))))
}

// hit 返回命中且启用的信号，用来回答"为什么拦"。
func (rs ruleSet) hit(sig map[string]bool) []string {
	var out []string
	for name, on := range sig {
		if on && rs.enabled[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (rs ruleSet) action(score int, hardBlock bool) string {
	switch {
	case hardBlock:
		return "block"
	case score >= 85:
		return "restrict"
	case score >= 60:
		return "mfa"
	case score >= 30:
		return "soft"
	default:
		return "allow"
	}
}

// ---------------- 存储：Redis 热态 ----------------

type hotStore struct{ rdb *redis.Client }

const (
	maxDevs  = 10
	trustTTL = 30 * 24 * time.Hour
)

func devKey(uid, did string) string { return "rsk:dev:" + uid + ":" + did }
func idxKey(uid, fp string) string  { return "rsk:idx:" + uid + ":" + fp }
func devsKey(uid string) string     { return "rsk:devs:" + uid }
func failKey(uid string) string     { return "rsk:fail:" + uid }

const modeKey = "rsk:mode"

// trustScript：加一台可信设备，超过上限就踢最旧的。
// 用 Lua 而不是"ZADD 完再 ZCARD 再 ZREM"：三步之间插进另一个请求，
// 就会有两台设备同时判断"我还没超上限"。上限是硬约束，必须原子。
var trustScript = redis.NewScript(`
-- KEYS[1] = rsk:devs:<uid>
-- ARGV[1] = device_id, ARGV[2] = now(unix), ARGV[3] = 上限, ARGV[4] = uid
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])
local n = redis.call('ZCARD', KEYS[1])
local max = tonumber(ARGV[3])
local uid = ARGV[4]
local evicted = {}
if n > max then
  local old = redis.call('ZRANGE', KEYS[1], 0, n - max - 1)
  for _, m in ipairs(old) do
    redis.call('ZREM', KEYS[1], m)
    -- 踢设备必须三处一起清：zset 成员、设备 hash、指纹索引。
    -- 只删 zset，索引会一直留着；一个月后索引条数就比设备数还多。
    local fp = redis.call('HGET', 'rsk:dev:'..uid..':'..m, 'fp')
    if fp then
      redis.call('DEL', 'rsk:idx:'..uid..':'..fp)
    end
    redis.call('DEL', 'rsk:dev:'..uid..':'..m)
    table.insert(evicted, m)
  end
end
return evicted
`)

// trust 记一台可信设备：设备 hash、指纹索引、zset 三处一起写。
func (s *hotStore) trust(ctx context.Context, uid, did, fp, full string) ([]string, error) {
	now := time.Now().Unix()
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, devKey(uid, did), "first", now, "last", now, "fp", fp, "full", full)
	pipe.Expire(ctx, devKey(uid, did), trustTTL)
	// SETNX：同一个指纹桶里已经有一台设备时，不覆盖它的索引。
	// 覆盖会让老设备"变成"新设备；不覆盖会让新设备"冒充"老设备——两害取轻，选不覆盖。
	pipe.SetNX(ctx, idxKey(uid, fp), did, trustTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	res, err := trustScript.Run(ctx, s.rdb, []string{devsKey(uid)}, did, now, maxDevs, uid).Result()
	if err != nil {
		return nil, err
	}
	var evicted []string
	if arr, ok := res.([]interface{}); ok {
		for _, v := range arr {
			evicted = append(evicted, fmt.Sprint(v))
		}
	}
	return evicted, nil
}

func (s *hotStore) trusted(ctx context.Context, uid, did string) (bool, string, string) {
	m, err := s.rdb.HGetAll(ctx, devKey(uid, did)).Result()
	if err != nil || len(m) == 0 {
		return false, "", ""
	}
	return true, m["fp"], m["full"]
}

func (s *hotStore) byFingerprint(ctx context.Context, uid, fp string) (string, error) {
	did, err := s.rdb.Get(ctx, idxKey(uid, fp)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return did, err
}

// revokeAll 删掉该用户全部可信设备。
// 靠 zset 里的成员遍历，不用 SCAN：撤销是安全事件里的高频动作，
// 而 SCAN 在大 key 空间要扫过整个库，高峰期就是一次全库抖动。
func (s *hotStore) revokeAll(ctx context.Context, uid string) (int, error) {
	dids, err := s.rdb.ZRange(ctx, devsKey(uid), 0, -1).Result()
	if err != nil {
		return 0, err
	}
	if len(dids) == 0 {
		return 0, nil
	}
	pipe := s.rdb.Pipeline()
	for _, did := range dids {
		_, fp, _ := s.trusted(ctx, uid, did)
		pipe.Del(ctx, devKey(uid, did))
		if fp != "" {
			pipe.Del(ctx, idxKey(uid, fp))
		}
	}
	pipe.Del(ctx, devsKey(uid))
	pipe.Del(ctx, failKey(uid))
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return len(dids), nil
}

func (s *hotStore) bumpFail(ctx context.Context, uid string) (int64, error) {
	pipe := s.rdb.TxPipeline()
	incr := pipe.Incr(ctx, failKey(uid))
	pipe.Expire(ctx, failKey(uid), 10*time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

func (s *hotStore) mode(ctx context.Context) string {
	v, err := s.rdb.Get(ctx, modeKey).Result()
	if err != nil || v == "" {
		return "enforce"
	}
	return v
}

// ---------------- 存储：PostgreSQL 冷态 ----------------

type coldStore struct{ pool *pgxpool.Pool }

const ddl = `
CREATE TABLE IF NOT EXISTS login_event (
  id         bigserial PRIMARY KEY,
  uid        text        NOT NULL,
  did        text        NOT NULL,
  fp         text        NOT NULL,
  fp_full    text        NOT NULL,
  score      int         NOT NULL,
  action     text        NOT NULL,
  signals    jsonb       NOT NULL,
  label      boolean     NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS login_event_score_idx ON login_event (score);
CREATE INDEX IF NOT EXISTS login_event_created_idx ON login_event (created_at);

CREATE TABLE IF NOT EXISTS risk_rule (
  name       text PRIMARY KEY,
  weight     numeric(4,2) NOT NULL,
  enabled    boolean NOT NULL DEFAULT true,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS risk_audit (
  id     bigserial PRIMARY KEY,
  actor  text NOT NULL,
  action text NOT NULL,
  detail text NOT NULL,
  at     timestamptz NOT NULL DEFAULT now()
);
`

var defaultRules = map[string]float64{
	"intercept":    -3.2,
	"new_device":   1.8,
	"velocity":     2.0,
	"bad_ip":       2.2,
	"failed":       1.2,
	"hosting":      1.6,
	"odd_hour":     0.8,
	"recent_reset": 2.0,
}

func (c *coldStore) init(ctx context.Context) error {
	if _, err := c.pool.Exec(ctx, ddl); err != nil {
		return err
	}
	for name, w := range defaultRules {
		if _, err := c.pool.Exec(ctx,
			`INSERT INTO risk_rule (name, weight, enabled) VALUES ($1,$2,true)
			 ON CONFLICT (name) DO NOTHING`, name, w); err != nil {
			return err
		}
	}
	return nil
}

func (c *coldStore) rules(ctx context.Context) (ruleSet, error) {
	rs := ruleSet{w: map[string]float64{}, enabled: map[string]bool{}}
	rows, err := c.pool.Query(ctx, `SELECT name, weight::float8, enabled FROM risk_rule`)
	if err != nil {
		return rs, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var w float64
		var on bool
		if err := rows.Scan(&name, &w, &on); err != nil {
			return rs, err
		}
		rs.w[name] = w
		rs.enabled[name] = on
	}
	return rs, rows.Err()
}

func (c *coldStore) insert(ctx context.Context, e loginEvent) error {
	_, err := c.pool.Exec(ctx,
		`INSERT INTO login_event (uid,did,fp,fp_full,score,action,signals,label)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		e.uid, e.did, e.fp, e.fpFull, e.score, e.action, e.signals, e.label)
	return err
}

// ---------------- 判定 ----------------

type loginReq struct {
	uid       string
	did       string // 客户端带来的 device_id，清缓存后为空
	fp        string // 慢变组哈希：只用来找回设备
	fpFull    string // 全字段哈希：只进分数与二次校验
	sig       map[string]bool
	leakedPwd bool // 硬规则输入：这个密码在泄露库里
}

type loginEvent struct {
	uid, did, fp, fpFull, action string
	score                        int
	signals                      []byte
	label                        bool
}

type decision struct {
	action  string
	score   int
	why     []string
	device  string
	verdict string // exact-trusted / recall-unverified / found-untrusted / new
	note    string
}

// decide 是一次登录的全部决策，只读热态。在线路径上不碰 PostgreSQL：
// 多一次数据库往返，登录 P99 就多一次抖动。
func decide(ctx context.Context, hot *hotStore, rs ruleSet, r loginReq) (decision, error) {
	d := decision{device: r.did, verdict: "new"}

	if r.did != "" {
		if ok, storedFP, storedFull := hot.trusted(ctx, r.uid, r.did); ok {
			switch {
			case storedFP == r.fp && storedFull == r.fpFull:
				d.verdict = "exact-trusted"
			default:
				// 记录在，但指纹对不上：可能是换了硬件，也可能是别人拿着这个 id。
				// 给一次无感挑战，不给零打扰。
				d.verdict = "recall-unverified"
				d.note = "设备在册但指纹变了"
			}
		}
	} else if r.fp != "" {
		found, err := hot.byFingerprint(ctx, r.uid, r.fp)
		if err != nil {
			return d, err
		}
		if found != "" {
			d.device = found
			ok, storedFP, storedFull := hot.trusted(ctx, r.uid, found)
			switch {
			case ok && storedFP == r.fp && storedFull == r.fpFull:
				d.verdict = "exact-trusted"
				d.note = "device_id 丢了，指纹找回同一台"
			case ok:
				d.verdict = "recall-unverified"
				d.note = "索引指向 " + found + "，但全字段指纹不一致"
			default:
				d.verdict = "found-untrusted"
				d.note = "索引命中，设备已过期或已撤销"
			}
		}
	}

	// 只有"完全对得上"才压掉 new_device；召回但没校验的，连同 new_device 一起算分。
	sig := map[string]bool{}
	for k, v := range r.sig {
		sig[k] = v
	}
	sig["new_device"] = d.verdict != "exact-trusted"

	score := rs.score(sig)
	hardBlock := r.leakedPwd && sig["new_device"]
	d.score = score
	d.why = rs.hit(sig)
	d.action = rs.action(score, hardBlock)

	// 召回不等于信任：靠指纹认回来的设备，最低也要走一次无感挑战。
	// 因为指纹只证明"像同一台"，不证明"是同一台"——同一个桶里可能还坐着另一台机器。
	if d.verdict == "recall-unverified" && d.action == "allow" {
		d.action = "soft"
	}
	return d, nil
}

// ---------------- 小工具 ----------------

func noerr(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	return v
}

func main() {
	addr := flag.String("redis", "127.0.0.1:6391", "Redis 地址")
	dsn := flag.String("pg", "postgres://postgres:pgpass@127.0.0.1:15433/risk?sslmode=disable", "PostgreSQL DSN")
	mode := flag.String("mode", "demo", "demo | observe | replay-pg | replay-redis | rescore")
	n := flag.Int("n", 200000, "replay 生成的登录条数")
	flag.Parse()

	ctx := context.Background()

	var cold *coldStore
	pool, err := pgxpool.New(ctx, *dsn)
	if err == nil {
		err = pool.Ping(ctx)
	}
	pgUp := err == nil
	if pgUp {
		cold = &coldStore{pool: pool}
		noerr(cold.init(ctx))
	} else {
		fmt.Printf("[warn] PostgreSQL 不可用（%v）：规则退回内置默认值，事件不落库\n", err)
	}

	rs := ruleSet{w: map[string]float64{}, enabled: map[string]bool{}}
	for k, v := range defaultRules {
		rs.w[k] = v
		rs.enabled[k] = true
	}
	if cold != nil {
		rs = must(cold.rules(ctx))
	}

	rdb := redis.NewClient(&redis.Options{Addr: *addr, DialTimeout: 300 * time.Millisecond})
	hot := &hotStore{rdb: rdb}

	switch *mode {
	case "demo":
		runDemo(ctx, hot, cold, rs)
	case "observe":
		runObserve(ctx, hot, rs)
	case "replay-pg":
		runReplay(ctx, hot, cold, rs, *n, "pg")
	case "replay-redis":
		runReplay(ctx, hot, cold, rs, *n, "redis")
	case "rescore":
		runRescore(ctx, cold, rs)
	default:
		fmt.Fprintf(os.Stderr, "未知 mode %q\n", *mode)
		os.Exit(2)
	}
}

// ---------------- demo：同一个用户的十步 ----------------

func runDemo(ctx context.Context, hot *hotStore, cold *coldStore, rs ruleSet) {
	uid := "u-01H8A"
	if err := hot.rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("[warn] Redis 不可用（%v）\n", err)
		runDegraded()
		return
	}
	hot.revokeAll(ctx, uid)
	hot.rdb.Set(ctx, modeKey, "enforce", 0)

	fmt.Println("===== demo：同一个用户的十步登录 =====")
	fmt.Println("| # | 场景 | 设备判定 | 分数 | 动作 | 为什么 |")
	fmt.Println("|---|---|---|---|---|---|")

	type step struct {
		req    loginReq
		label  string
		trust  bool
		revoke bool
	}
	steps := []step{
		{label: "新设备 + 凌晨 2 点 + 密码错 3 次",
			req: loginReq{uid: uid, fp: "d894d3c0", fpFull: "de87b940",
				sig: map[string]bool{"odd_hour": true, "failed": true}}},
		{label: "验证码通过，记可信设备 30 天", trust: true,
			req: loginReq{uid: uid, did: "d-7f31", fp: "d894d3c0", fpFull: "de87b940"}},
		{label: "同一台设备再来一次",
			req: loginReq{uid: uid, did: "d-7f31", fp: "d894d3c0", fpFull: "de87b940"}},
		{label: "清了缓存：device_id 没了",
			req: loginReq{uid: uid, fp: "d894d3c0", fpFull: "de87b940"}},
		{label: "浏览器升级：全字段变了，慢变组没变",
			req: loginReq{uid: uid, fp: "d894d3c0", fpFull: "1a02bb7c"}},
		{label: "同型号另一台机器，撞进同一个指纹桶",
			req: loginReq{uid: uid, fp: "d894d3c0", fpFull: "5c9e0a11",
				sig: map[string]bool{"odd_hour": true}}},
		{label: "可信设备，但机房 IP + 凌晨 + 半小时前的失败",
			req: loginReq{uid: uid, did: "d-7f31", fp: "d894d3c0", fpFull: "de87b940",
				sig: map[string]bool{"hosting": true, "odd_hour": true, "velocity": true, "failed": true}}},
		{label: "硬规则：泄露密码 + 新设备",
			req: loginReq{uid: uid, did: "d-b2c9", fp: "3a11ff02", fpFull: "77aa3109",
				leakedPwd: true}},
		{label: "改密：撤销该用户全部可信设备", revoke: true},
		{label: "改密后 1 小时内，旧设备再来",
			req: loginReq{uid: uid, did: "", fp: "d894d3c0", fpFull: "de87b940",
				sig: map[string]bool{"recent_reset": true}}},
	}

	dropped := 0
	for i, s := range steps {
		if s.revoke {
			before := must(hot.rdb.ZCard(ctx, devsKey(uid)).Result())
			n := must(hot.revokeAll(ctx, uid))
			fmt.Printf("| %d | %s | — | — | revoke | 删掉 %d 台设备（zset 原有 %d 台） |\n", i+1, s.label, n, before)
			continue
		}
		d := must(decide(ctx, hot, rs, s.req))
		why := strings.Join(d.why, "+")
		if why == "" {
			why = "无信号"
		}
		if d.note != "" {
			why += "；" + d.note
		}
		fmt.Printf("| %d | %s | %s | %d | %s | %s |\n", i+1, s.label, d.verdict, d.score, d.action, why)

		if cold != nil {
			sigJSON, _ := json.Marshal(d.why)
			if err := cold.insert(ctx, loginEvent{uid: uid, did: d.device, fp: s.req.fp,
				fpFull: s.req.fpFull, score: d.score, action: d.action, signals: sigJSON}); err != nil {
				dropped++
			}
		} else {
			dropped++
		}
		if s.trust {
			ev := must(hot.trust(ctx, uid, "d-7f31", s.req.fp, s.req.fpFull))
			if len(ev) > 0 {
				fmt.Printf("|   | 可信设备已满 %d 台 | — | — | 踢掉 %s | 上限是硬约束 |\n", maxDevs, strings.Join(ev, ","))
			}
		}
	}
	fmt.Printf("\nzset 里剩下的可信设备数 = %d\n", must(hot.rdb.ZCard(ctx, devsKey(uid)).Result()))
	if dropped > 0 {
		fmt.Printf("未落库的登录事件 = %d 条：判定照常，但回测和事后审计从这一刻起断档\n", dropped)
	}

	// 可信设备上限：连记 12 台，看第 11 台起谁被踢
	fmt.Println("\n===== 可信设备上限：连记 12 台，上限 10 =====")
	hot.revokeAll(ctx, uid)
	for i := 1; i <= 12; i++ {
		did := fmt.Sprintf("d-%02d", i)
		ev := must(hot.trust(ctx, uid, did, fmt.Sprintf("fp-%02d", i), fmt.Sprintf("fu-%02d", i)))
		card := must(hot.rdb.ZCard(ctx, devsKey(uid)).Result())
		if len(ev) > 0 {
			fmt.Printf("记第 %2d 台 → zset %d 台，踢掉 %s\n", i, card, strings.Join(ev, ","))
		} else {
			fmt.Printf("记第 %2d 台 → zset %d 台\n", i, card)
		}
	}
	fmt.Println("不设上限的后果：正常用户半年能攒出几十台“可信设备”，攻击者养一台也一样安全。")
}

// runDegraded：Redis 挂了。风控必须放行 + 告警，不能让全站登不进来。
func runDegraded() {
	fmt.Println("===== Redis 不可达时的降级路径 =====")
	fmt.Println("| # | 场景 | 判定 | 实际结果 |")
	fmt.Println("|---|---|---|---|")
	for i, s := range []string{"新设备 + 凌晨", "可信设备重登", "换机房 IP 再登"} {
		fmt.Printf("| %d | %s | 无风控 | 放行 + 告警 |\n", i+1, s)
	}
	fmt.Println("\n风控是「降低概率」的组件，不是「决定对错」的组件。它挂了，登录必须还能用。")
	fmt.Println("代价：这段时间的欺诈全部放行，只能靠事后审计与批量回捞补。")
	fmt.Println("反过来做（fail-close）等于给攻击者一个开关：打满风控依赖，全站就登不进来。")
}

// ---------------- observe：只记录、不干预 ----------------

func runObserve(ctx context.Context, hot *hotStore, rs ruleSet) {
	uid := "u-01H8A"
	hot.rdb.Set(ctx, modeKey, "observe", 0)
	defer hot.rdb.Set(ctx, modeKey, "enforce", 0)

	fmt.Println("===== observe：同一批登录，只算分、只记录 =====")
	fmt.Println("| # | 机房 IP | 凌晨 | 分数 | 会执行的动作 | 实际结果 |")
	fmt.Println("|---|---|---|---|---|---|")
	r := rand.New(rand.NewSource(7))
	would := 0
	for i := 1; i <= 8; i++ {
		req := loginReq{uid: uid, fp: "ob-" + fmt.Sprint(i), fpFull: "obf-" + fmt.Sprint(i),
			sig: map[string]bool{
				"hosting":  r.Float64() < 0.40,
				"odd_hour": r.Float64() < 0.30,
				"bad_ip":   r.Float64() < 0.20,
				"velocity": r.Float64() < 0.10,
			}}
		d := must(decide(ctx, hot, rs, req))
		if d.action != "allow" {
			would++
		}
		fmt.Printf("| %d | %v | %v | %d | %s | 放行 |\n", i, req.sig["hosting"], req.sig["odd_hour"], d.score, d.action)
	}
	fmt.Printf("\n八次登录里 enforce 会动 %d 次，observe 实际动 0 次。\n", would)
	fmt.Println("首月必须跑 observe：没有自己流量上的误杀率，enforce 就是拿真实用户做实验。")
}

// ---------------- replay：阈值回测 ----------------

func genEvents(r *rand.Rand, n int) []loginEvent {
	out := make([]loginEvent, 0, n)
	for i := 0; i < n; i++ {
		fraud := r.Float64() < 0.005
		p := []float64{0.10, 0.01, 0.03, 0.10, 0.02, 0.05}
		if fraud {
			p = []float64{0.90, 0.50, 0.60, 0.50, 0.50, 0.40}
		}
		names := []string{"new_device", "velocity", "bad_ip", "failed", "hosting", "odd_hour"}
		sig := map[string]bool{}
		var hit []string
		for j, name := range names {
			if r.Float64() < p[j] {
				sig[name] = true
				hit = append(hit, name)
			}
		}
		sort.Strings(hit)
		b, _ := json.Marshal(hit)
		out = append(out, loginEvent{uid: fmt.Sprintf("u-%06d", i%5000), did: fmt.Sprintf("d-%06d", i),
			fp: fmt.Sprintf("fp-%06d", i), fpFull: fmt.Sprintf("fu-%06d", i), signals: b, label: fraud})
	}
	return out
}

func runReplay(ctx context.Context, hot *hotStore, cold *coldStore, rs ruleSet, n int, where string) {
	if cold == nil {
		fmt.Println("replay 需要 PostgreSQL")
		return
	}
	hot.rdb.Del(ctx, "rsk:events")

	evs := genEvents(rand.New(rand.NewSource(2026)), n)

	// 写：两条路都只写入，不做任何聚合，耗时才可比。
	t0 := time.Now()
	if where == "pg" {
		_, err := cold.pool.Exec(ctx, `TRUNCATE login_event RESTART IDENTITY`)
		noerr(err)
		batch := &pgx.Batch{}
		for i, e := range evs {
			score := rs.score(sigOf(e.signals))
			batch.Queue(`INSERT INTO login_event (uid,did,fp,fp_full,score,action,signals,label)
			             VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				e.uid, e.did, e.fp, e.fpFull, score, rs.action(score, false), e.signals, e.label)
			if i%1000 == 999 {
				noerr(cold.pool.SendBatch(ctx, batch).Close())
				batch = &pgx.Batch{}
			}
		}
		if batch.Len() > 0 {
			noerr(cold.pool.SendBatch(ctx, batch).Close())
		}
	} else {
		pipe := hot.rdb.Pipeline()
		for i, e := range evs {
			score := rs.score(sigOf(e.signals))
			pipe.XAdd(ctx, &redis.XAddArgs{Stream: "rsk:events",
				Values: map[string]interface{}{"s": score, "l": e.label}})
			if i%1000 == 999 {
				_, err := pipe.Exec(ctx)
				noerr(err)
				pipe = hot.rdb.Pipeline()
			}
		}
		_, err := pipe.Exec(ctx)
		noerr(err)
	}
	writeMs := time.Since(t0)

	fmt.Printf("===== 写入 %d 条登录事件（store=%s）耗时 %v =====\n\n", n, where, writeMs.Round(time.Millisecond))

	var total, fraud, legit int
	for _, e := range evs {
		total++
		if e.label {
			fraud++
		} else {
			legit++
		}
	}

	type bucket struct{ all, fraud, legit int }
	bk := [3]bucket{}
	var soft, mfa, restrict int

	t1 := time.Now()
	if where == "pg" {
		// PostgreSQL：三条阈值一条 SQL 出完，分档账再一条。
		rows, err := cold.pool.Query(ctx, `
			SELECT t.th,
			       round(100.0*count(*) FILTER (WHERE e.score>=t.th)/count(*),2),
			       round(100.0*count(*) FILTER (WHERE e.score>=t.th AND e.label)
			             /nullif(count(*) FILTER (WHERE e.label),0),1),
			       round(100.0*count(*) FILTER (WHERE e.score>=t.th AND NOT e.label)
			             /nullif(count(*) FILTER (WHERE NOT e.label),0),2)
			  FROM login_event e CROSS JOIN (VALUES (30),(60),(85)) AS t(th)
			 GROUP BY t.th ORDER BY t.th`)
		noerr(err)
		fmt.Println("| 阈值 | 触发处置的登录占比 | 抓到的欺诈占比 | 被误伤的正常登录占比 |")
		fmt.Println("|---|---|---|---|")
		for rows.Next() {
			var th int
			var a, f, l float64
			noerr(rows.Scan(&th, &a, &f, &l))
			fmt.Printf("| %d | %.2f%% | %.1f%% | %.2f%% |\n", th, a, f, l)
		}
		rows.Close()
		noerr(cold.pool.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE action='soft'),
			       count(*) FILTER (WHERE action='mfa'),
			       count(*) FILTER (WHERE action='restrict')
			  FROM login_event`).Scan(&soft, &mfa, &restrict))
	} else {
		// Redis：没有 SQL，只能把流整段拉回进程里自己数。
		var last = "-"
		for {
			// "(" 前缀表示排他：否则最后一条会被反复返回，循环停不下来。
			xs, err := hot.rdb.XRangeN(ctx, "rsk:events", last, "+", 1000).Result()
			noerr(err)
			if len(xs) == 0 {
				break
			}
			for _, x := range xs {
				var s int
				fmt.Sscan(fmt.Sprint(x.Values["s"]), &s)
				raw := fmt.Sprint(x.Values["l"])
				label := raw == "true" || raw == "1" // go-redis 把 bool 写成 "1"/"0"
				switch {
				case s >= 85:
					restrict++
				case s >= 60:
					mfa++
				case s >= 30:
					soft++
				}
				for j, th := range []int{30, 60, 85} {
					if s >= th {
						bk[j].all++
						if label {
							bk[j].fraud++
						} else {
							bk[j].legit++
						}
					}
				}
			}
			last = "(" + xs[len(xs)-1].ID
		}
		fmt.Println("| 阈值 | 触发处置的登录占比 | 抓到的欺诈占比 | 被误伤的正常登录占比 |")
		fmt.Println("|---|---|---|---|")
		for j, th := range []int{30, 60, 85} {
			fmt.Printf("| %d | %.2f%% | %.1f%% | %.2f%% |\n", th,
				100*float64(bk[j].all)/float64(total),
				100*float64(bk[j].fraud)/float64(fraud),
				100*float64(bk[j].legit)/float64(legit))
		}
	}
	readMs := time.Since(t1)

	fmt.Printf("\n回测耗时 %v（store=%s，%d 条）\n", readMs.Round(time.Millisecond), where, n)
	fmt.Printf("\n分档：无感 %d（%.2f%%）｜二次验证 %d（%.2f%%）｜限权 %d（%.2f%%）\n",
		soft, 100*float64(soft)/float64(n), mfa, 100*float64(mfa)/float64(n), restrict, 100*float64(restrict)/float64(n))
	fmt.Printf("按日登录 100 万折算：二次验证约 %.0f 次/天；两成走短信 = %.0f 条/天 × 0.04 元 ≈ %.0f 元/天 ≈ %.1f 万元/月\n",
		1e6*float64(mfa)/float64(n), 1e6*float64(mfa)/float64(n)*0.2,
		1e6*float64(mfa)/float64(n)*0.2*0.04, 1e6*float64(mfa)/float64(n)*0.2*0.04*30/10000)
}

// rescore：关掉一条误杀高的规则，用同一批历史事件重算。
// 这就是"可退"：不回滚版本，先在回测里看关掉会怎样。
func runRescore(ctx context.Context, cold *coldStore, rs ruleSet) {
	if cold == nil {
		fmt.Println("rescore 需要 PostgreSQL")
		return
	}
	type stat struct{ soft, mfa, block, caught, legit, total int }
	calc := func(rs ruleSet) stat {
		var s stat
		rows, err := cold.pool.Query(ctx, `SELECT signals, label FROM login_event`)
		noerr(err)
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var label bool
			noerr(rows.Scan(&raw, &label))
			score := rs.score(sigOf(raw))
			s.total++
			switch {
			case score >= 85:
				s.block++
			case score >= 60:
				s.mfa++
			case score >= 30:
				s.soft++
			default:
				if !label {
					s.legit++
				}
				continue
			}
			if label {
				s.caught++
			}
		}
		return s
	}

	base := calc(rs)
	fmt.Println("===== 关掉一条误杀高的规则，回测里会发生什么（同一批历史事件） =====")
	fmt.Printf("现在（odd_hour 启用）：挑战 %.2f%%（无感 %.2f + 短信 %.2f + 限权 %.2f），抓到欺诈 %d 条\n",
		100*float64(base.soft+base.mfa+base.block)/float64(base.total),
		100*float64(base.soft)/float64(base.total), 100*float64(base.mfa)/float64(base.total),
		100*float64(base.block)/float64(base.total), base.caught)

	// 改库，不是改内存：线上生效和回测读同一张表
	_, err := cold.pool.Exec(ctx,
		`UPDATE risk_rule SET enabled=false, updated_at=now() WHERE name='odd_hour'`)
	noerr(err)
	_, err = cold.pool.Exec(ctx,
		`INSERT INTO risk_audit (actor,action,detail) VALUES ('oncall','rule.disable','夜班误杀偏高，先关')`)
	noerr(err)

	off := calc(must(cold.rules(ctx)))
	fmt.Printf("关掉 odd_hour      ：挑战 %.2f%%（无感 %.2f + 短信 %.2f + 限权 %.2f），抓到欺诈 %d 条\n",
		100*float64(off.soft+off.mfa+off.block)/float64(off.total),
		100*float64(off.soft)/float64(off.total), 100*float64(off.mfa)/float64(off.total),
		100*float64(off.block)/float64(off.total), off.caught)
	fmt.Printf("少的挑战：%.2f 个百分点；少抓的欺诈：%d 条\n",
		100*float64((base.soft+base.mfa+base.block)-(off.soft+off.mfa+off.block))/float64(base.total),
		base.caught-off.caught)

	fmt.Println("\n审计表（谁改的、什么时候、为什么）：")
	rows, err := cold.pool.Query(ctx, `SELECT actor, action, detail, at FROM risk_audit ORDER BY id DESC LIMIT 3`)
	if err == nil {
		defer rows.Close()
		fmt.Println("| actor | action | detail | at |")
		fmt.Println("|---|---|---|---|")
		for rows.Next() {
			var a, act, det string
			var at time.Time
			if err := rows.Scan(&a, &act, &det, &at); err == nil {
				fmt.Printf("| %s | %s | %s | %s |\n", a, act, det, at.Format("2006-01-02 15:04:05"))
			}
		}
	}

	_, err = cold.pool.Exec(ctx, `UPDATE risk_rule SET enabled=true, updated_at=now() WHERE name='odd_hour'`)
	noerr(err)
}

func sigOf(raw []byte) map[string]bool {
	var names []string
	_ = json.Unmarshal(raw, &names)
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}
