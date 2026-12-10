// 生产版：真实 Redis 8.10.2 + go-redis v9.7.0。
//
// 它回答的问题和原理版不同：原理版证明「状态机能走通」，这一版证明四件原理版做不到的事——
//  1. 多副本共享同一份轮转状态（家族不会分叉）；
//  2. 「检查 + 标记」在一段 Lua 里原子完成（并发重试不会各自签发新令牌）；
//  3. 弱网重试落在宽限期内是幂等的，超过宽限期才判重放；
//  4. 撤销能立刻生效（jti 黑名单 / family 撤销 / 用户版本号），且依赖挂掉时 fail-open。
//
// 跑法见同目录 verify.sh；所有时间都由 -now 注入，不 sleep 20 秒。
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	refreshTTL = 30 * 24 * time.Hour // refresh token 的绝对寿命
	accessTTL  = 15 * time.Minute    // access token TTL：撤销窗口的上界
)

// ---------- ES256 令牌：真的签、真的验，因为「本地验签成本」要用它量 ----------

type claims struct {
	Sub    string `json:"sub"`
	Tenant string `json:"tenant"`
	Sid    string `json:"sid"`
	Fam    string `json:"fam"`
	Jti    string `json:"jti"`
	Tv     int    `json:"tv"`
	Iat    int64  `json:"iat"`
	Exp    int64  `json:"exp"`
}

var headerB64 = b64([]byte(`{"alg":"ES256","typ":"JWT","kid":"k-2026-12"}`))

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func signToken(priv *ecdsa.PrivateKey, c claims) string {
	body, _ := json.Marshal(c)
	signing := headerB64 + "." + b64(body)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		panic(err)
	}
	sig := make([]byte, 64) // ES256 的签名是 r||s 各 32 字节，不是 ASN.1
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + b64(sig)
}

// verifyToken 只做密码学校验，不查任何外部存储——这正是「本地验签」便宜的原因。
func verifyToken(pub *ecdsa.PublicKey, tok string, now time.Time) (claims, error) {
	var c claims
	parts := strings.SplitN(tok, ".", 3)
	if len(parts) != 3 {
		return c, fmt.Errorf("令牌格式错误")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return c, fmt.Errorf("签名段长度错误")
	}
	r := new(big.Int).SetBytes(sig[:32])
	ss := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, sum[:], r, ss) {
		return c, fmt.Errorf("验签失败")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(body, &c) != nil {
		return c, fmt.Errorf("载荷解析失败")
	}
	if now.Unix() >= c.Exp {
		return c, fmt.Errorf("已过期")
	}
	return c, nil
}

// ---------- 生产版存储：四类 key ----------
//
//	rt:<id>                hash{family, usedAt, next}   一把 refresh token 的记录（EX = refreshTTL）
//	fam:<family>:revoked   string                       整族撤销（重放检测触发）
//	user:<uid>:tv          int                          用户级版本号（改密 / 登出全部设备 +1）
//	revoked:jti:<jti>      string                       单令牌撤销（EX = accessTTL）

type Store struct {
	rdb   *redis.Client
	priv  *ecdsa.PrivateKey
	grace time.Duration
}

// rotateScript 把「读状态 → 判断 → 标记已用 → 签发下一条」压进一段 Lua：
// Redis 单线程执行脚本，这四步之间不会有别的客户端插进来。原理版的 map 做不到这一点。
var rotateScript = redis.NewScript(`
local family = redis.call('HGET', KEYS[1], 'family')
if not family then return {'MISSING', ''} end
if redis.call('EXISTS', KEYS[2]) == 1 then return {'REVOKED', ''} end

local usedAt = tonumber(redis.call('HGET', KEYS[1], 'usedAt') or '0')
local now, grace = tonumber(ARGV[1]), tonumber(ARGV[2])
if usedAt > 0 then
  if now - usedAt <= grace then
    -- 宽限期：同一次刷新的并发/重试，返回同一条新令牌，幂等
    return {'GRACE', redis.call('HGET', KEYS[1], 'next')}
  end
  redis.call('SET', KEYS[2], '1', 'EX', ARGV[4])   -- 超过宽限期才判重放，整族撤销
  return {'REPLAY', ''}
end

redis.call('HSET', KEYS[1], 'usedAt', ARGV[1], 'next', ARGV[3])
redis.call('HSET', KEYS[3], 'family', family)
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('EXPIRE', KEYS[3], ARGV[4])
return {'OK', ARGV[3]}
`)

func newID(p string) string {
	b := make([]byte, 4)
	rand.Read(b)
	return p + "-" + hex.EncodeToString(b)
}

func (s *Store) login(ctx context.Context, uid, tenant string) (access, refresh string, fam string) {
	fam, refresh = newID("fam"), newID("rt")
	tv, err := s.rdb.Get(ctx, "user:"+uid+":tv").Int()
	if err != nil && err != redis.Nil {
		panic(err)
	}
	now := time.Now()
	s.rdb.HSet(ctx, "rt:"+refresh, "family", fam)
	s.rdb.Expire(ctx, "rt:"+refresh, refreshTTL)
	c := claims{Sub: uid, Tenant: tenant, Sid: newID("sess"), Fam: fam, Jti: newID("jti"),
		Tv: tv, Iat: now.Unix(), Exp: now.Add(accessTTL).Unix()}
	return signToken(s.priv, c), refresh, fam
}

func (s *Store) rotate(ctx context.Context, oldID string, now time.Time) (string, string) {
	next := newID("rt")
	fam := "" // 只有 OK 分支用得上，脚本里不返回
	_ = fam
	keys := []string{"rt:" + oldID, "fam:" + famOf(ctx, s.rdb, oldID) + ":revoked", "rt:" + next}
	res, err := rotateScript.Run(ctx, s.rdb, keys,
		now.UnixMilli(), s.grace.Milliseconds(), next, int(refreshTTL.Seconds())).Slice()
	if err != nil {
		return "", "REDIS_DOWN"
	}
	verdict, _ := res[0].(string)
	newID, _ := res[1].(string)
	return newID, verdict
}

// famOf 只在拼 key 时读一次 family；真正的一致性判定仍在脚本里。
func famOf(ctx context.Context, rdb *redis.Client, id string) string {
	f, _ := rdb.HGet(ctx, "rt:"+id, "family").Result()
	return f
}

// verifyAccess = 本地验签（fail-closed）+ 撤销检查（fail-open）。
func (s *Store) verifyAccess(ctx context.Context, tok string, now time.Time) (claims, string, string) {
	c, err := verifyToken(&s.priv.PublicKey, tok, now)
	if err != nil {
		return c, "拒绝", "验签/过期：" + err.Error() // 密码学失败绝不放行
	}
	// 1) 单令牌撤销
	n, err := s.rdb.Exists(ctx, "revoked:jti:"+c.Jti).Result()
	if err != nil {
		return c, "放行(降级)", fmt.Sprintf("撤销列表不可用（%v），fail-open，撤销延迟 ≤ %s", err, accessTTL)
	}
	if n == 1 {
		return c, "拒绝", "jti 在黑名单"
	}
	// 2) 整族撤销
	n, err = s.rdb.Exists(ctx, "fam:"+c.Fam+":revoked").Result()
	if err != nil {
		return c, "放行(降级)", "家族撤销状态不可用，fail-open"
	}
	if n == 1 {
		return c, "拒绝", "family 已撤销"
	}
	// 3) 用户级版本号：改密 / 登出全部设备后，旧令牌立刻失效
	tv, err := s.rdb.Get(ctx, "user:"+c.Sub+":tv").Int()
	if err != nil && err != redis.Nil {
		return c, "放行(降级)", "版本号不可用，fail-open"
	}
	if c.Tv < tv {
		return c, "拒绝", fmt.Sprintf("令牌 tv=%d < 服务端 tv=%d（改密/登出全部设备）", c.Tv, tv)
	}
	return c, "放行", ""
}

// ---------- 演示 ----------

var row int

func step(action, result, note string) {
	row++
	fmt.Printf("| %d | %s | %s | %s |\n", row, action, result, note)
}

func main() {
	addr := flag.String("redis", "127.0.0.1:6390", "Redis 地址")
	graceMs := flag.Int("grace", 20000, "轮转宽限期（毫秒），0 = 严格模式")
	nowShift := flag.Int("shift", 0, "把「现在」往后拨的秒数，用来免 sleep 地跨过宽限期")
	mode := flag.String("mode", "main", "main | restart-check")
	flag.Parse()

	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: *addr, DialTimeout: 300 * time.Millisecond,
		ReadTimeout: 300 * time.Millisecond, WriteTimeout: 300 * time.Millisecond})
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("连不上 Redis %s：%v\n", *addr, err)
		os.Exit(1)
	}
	rdb.FlushDB(ctx)

	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s := &Store{rdb: rdb, priv: priv, grace: time.Duration(*graceMs) * time.Millisecond}
	base := time.Now().Add(time.Duration(*nowShift) * time.Second)

	fmt.Println("| # | 动作 | 结果 | 说明 |")
	fmt.Println("|---|---|---|---|")

	// 1 登录
	access, refresh, fam := s.login(ctx, "u-01H8A", "t-acme")
	_, v, _ := s.verifyAccess(ctx, access, base)
	step("登录 u-01H8A", "签发 access + "+refresh, "access 本地验签："+v)

	// 2 正常刷新
	next1, v1 := s.rotate(ctx, refresh, base)
	step("刷新 "+refresh, v1+" → "+next1, "旧令牌标记已用，签发下一条")

	// 3 宽限期内重试（弱网：客户端没收到响应，重发同一个 token，+5s 到）
	next1b, v2 := s.rotate(ctx, refresh, base.Add(5*time.Second))
	note := fmt.Sprintf("幂等：返回同一条新令牌（%v）", v2 == "GRACE" && next1 == next1b)
	if *graceMs == 0 {
		note = "宽限期=0：弱网重试被判重放，整族撤销 = 误杀"
	}
	step("弱网重试同一个 "+refresh+"（+5s）", v2+" → "+next1b, note)

	// 4 超过宽限期再重放（攻击者手里有旧令牌，+40s）
	_, v3 := s.rotate(ctx, refresh, base.Add(40*time.Second))
	step("超宽限期重放 "+refresh+"（+40s）", v3, "整族撤销 fam="+fam)

	// 5 受害者手里的最新令牌也被牵连
	_, v4 := s.rotate(ctx, next1, base.Add(41*time.Second))
	step("受害者续期 "+next1, v4, "重放的代价：正常用户被踢下线")

	// 6 撤销后，已签发的 access token 立刻被拒
	_, v5, why5 := s.verifyAccess(ctx, access, base.Add(42*time.Second))
	step("受害者用旧 access 请求", v5, why5)

	// 7 改密：用户版本号 +1，所有设备立刻失效
	rdb.Incr(ctx, "user:u-01H8A:tv")
	a2, _, _ := s.login(ctx, "u-01H8A", "t-acme")
	rdb.Incr(ctx, "user:u-01H8A:tv") // 模拟「改密」发生在 a2 签发之后
	_, v6, why6 := s.verifyAccess(ctx, a2, base)
	step("改密后旧 access 继续请求", v6, why6)

	// 8 登出单设备：只杀这一个 jti，TTL 与 access TTL 对齐
	a3, _, _ := s.login(ctx, "u-01H8A", "t-acme")
	pc, _, _ := s.verifyAccess(ctx, a3, base)
	rdb.Set(ctx, "revoked:jti:"+pc.Jti, 1, accessTTL)
	ttl := rdb.TTL(ctx, "revoked:jti:"+pc.Jti).Val()
	_, v7, why7 := s.verifyAccess(ctx, a3, base)
	step("登出单设备（按 jti）", v7, fmt.Sprintf("%s，黑名单 TTL=%s", why7, ttl))

	// 9 并发 30 个重试打同一个 refresh：Lua 原子性 → 只签发一条新令牌
	_, rbranch, famB := s.login(ctx, "u-02", "t-acme")
	var wg sync.WaitGroup
	var mu sync.Mutex
	verdicts := map[string]int{}
	newIDs := map[string]int{}
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, v := s.rotate(ctx, rbranch, base)
			mu.Lock()
			verdicts[v]++
			if id != "" {
				newIDs[id]++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	step(fmt.Sprintf("30 并发重试同一个 %s", rbranch),
		fmt.Sprintf("%v", verdicts), fmt.Sprintf("族 %s 只签发 %d 条新令牌", famB, len(newIDs)))

	// 10 撤销依赖挂掉：fail-open 放行 + 告警；轮转必须 fail-closed
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6399",
		DialTimeout: 200 * time.Millisecond, ReadTimeout: 200 * time.Millisecond})
	sd := &Store{rdb: dead, priv: priv, grace: s.grace}
	a4, r4, _ := s.login(ctx, "u-03", "t-acme")
	_, v8, why8 := sd.verifyAccess(ctx, a4, base)
	step("撤销列表连不上（6399 无服务）", v8, why8)
	_, v9 := sd.rotate(ctx, r4, base)
	step("同样状态下刷新", v9, "轮转没有兜底，必须 fail-closed（返回 503）")

	// 11 令牌体积与本地验签成本（真量，不是估）
	tok := a4
	start := time.Now()
	const n = 5000
	for i := 0; i < n; i++ {
		verifyToken(&priv.PublicKey, tok, base)
	}
	per := time.Since(start) / n
	step(fmt.Sprintf("本地验签 %d 次", n), fmt.Sprintf("%.1f µs/次", float64(per.Nanoseconds())/1000),
		fmt.Sprintf("令牌 %d 字节（%d 条声明）", len(tok), 8))

	if *mode == "restart-check" {
		rdb.Set(ctx, "revoked:jti:probe", 1, accessTTL)
		fmt.Println("\nrestart-check：已写入 revoked:jti:probe，TTL =", rdb.TTL(ctx, "revoked:jti:probe").Val())
		return
	}

	fmt.Println("\n当前 Redis 里与令牌生命周期相关的 key：")
	for _, k := range rdb.Keys(ctx, "*").Val() {
		t := rdb.Type(ctx, k).Val()
		ttl := rdb.TTL(ctx, k).Val()
		shown := ttl.Round(time.Second).String()
		if ttl < 0 {
			shown = "永久（未设过期）"
		}
		fmt.Printf("  %-28s type=%-6s ttl=%s\n", k, t, shown)
	}
}
