// 第 65 章 多租户 SaaS · 五笔账
// 只用 Go 标准库：把 65.1–65.5 每节「原理版」的同一组输入搬进一个程序，
// 每节一行输出，用来核对概论里的数字与各节能不能对上。
// 不读文件、不联网、不取当前时间；只有 [2] 的加密用了 crypto/rand 生成密钥，
// 但输出只打印「长度 + 解密成功/失败」，不依赖随机数的具体值。
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"sort"
	"strings"
	"time"
)

func main() {
	fmt.Println("第 65 章 多租户 SaaS · 五笔账（与 65.1–65.5 每节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1]  " + account1Routing())
	fmt.Println("[2]  " + account2Compliance())
	fmt.Println("[3]  " + account3BillingQuota())
	fmt.Println("[4]  " + account4ConfigVersion())
	fmt.Println("[5]  " + account5TenantCanary())
	fmt.Println()
	fmt.Println("五行都来自同一套输入：把它们连起来读，就是从「数据放哪」到「变更怎么放」的一条多租户底线。")
}

// ---------------------------------------------------------------- [1] 65.1 租户路由

type route struct {
	dsn   string
	state string // active / migrating / disabled
}

func resolveTenant(meta map[string]route, tenant string) (string, string) {
	row, found := meta[tenant]
	if !found {
		return "", "fail closed: " + tenant
	}
	if row.state != "active" {
		return "", "fail closed: " + tenant + " state=" + row.state
	}
	return row.dsn, ""
}

func account1Routing() string {
	meta := map[string]route{
		"t-001": {"pool-a", "active"},
		"t-002": {"pool-a", "active"},
		"t-003": {"dedicated-9", "active"},
		"t-004": {"pool-a", "migrating"},
	}
	var parts []string
	routed, denied := 0, 0
	for _, t := range []string{"t-001", "t-002", "t-003", "t-004", "t-005"} {
		dsn, errText := resolveTenant(meta, t)
		if errText != "" {
			denied++
			parts = append(parts, t+"→拒绝("+errText+")")
			continue
		}
		routed++
		parts = append(parts, t+"→"+dsn)
	}
	// 变更通知：t-003 从 dedicated-9 迁到 pool-b，下一次解析立刻拿到新值（不等 TTL）
	meta["t-003"] = route{"pool-b", "active"}
	after, _ := resolveTenant(meta, "t-003")
	return fmt.Sprintf("租户隔离：%s（路由 %d/5、fail-closed %d/5）；变更通知后 t-003→%s",
		strings.Join(parts, "、"), routed, denied, after)
}

// ---------------------------------------------------------------- [2] 65.2 导出 / 擦除 / nonce

func pageOffset(ids []int, off, lim int) []int {
	var out []int
	for i := off; i < len(ids) && i < off+lim; i++ {
		out = append(out, ids[i])
	}
	return out
}

func pageKeyset(ids []int, after, snapshotMax, lim int) []int {
	var out []int
	for _, id := range ids {
		if id > after && id <= snapshotMax && len(out) < lim {
			out = append(out, id)
		}
	}
	return out
}

func seal(g cipher.AEAD, plain, aad []byte) []byte {
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return append(nonce, g.Seal(nil, nonce, plain, aad)...)
}

func mustGCM(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return g
}

func openGCM(g cipher.AEAD, ct, aad []byte) ([]byte, error) {
	ns := g.NonceSize()
	return g.Open(nil, ct[:ns], ct[ns:], aad)
}

func xorBytes(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func account2Compliance() string {
	// 导出：12 行 id=1..12，导出中途回填 id=-2、-1，已导出 1..10，看第 3 页
	ids := []int{-2, -1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	off := pageOffset(ids, 10, 5)
	key := pageKeyset(ids, 10, 12, 5)

	// crypto-shredding：AES-256-GCM，密文 = 12 字节 nonce + 明文 24 字节 + 16 字节 tag = 52 字节
	kek := make([]byte, 32)
	dek1 := make([]byte, 32)
	dek2 := make([]byte, 32)
	rand.Read(kek)
	rand.Read(dek1)
	rand.Read(dek2)
	kekGCM := mustGCM(kek)
	wrapped1 := seal(kekGCM, dek1, []byte("dek/t-001"))
	wrapped2 := seal(kekGCM, dek2, []byte("dek/t-002"))
	aad := func(t string) []byte { return []byte(t + "|records.email") }
	ct1 := seal(mustGCM(dek1), []byte("alice@a.example"), aad("t-001"))
	ct2 := seal(mustGCM(dek2), []byte("user-00001@t-002.example"), aad("t-002"))
	backup2 := append([]byte(nil), ct2...) // 备份里仍有 t-002 的密文副本
	ct2Len := len(backup2)

	// 销毁 t-002：清零内存里的 DEK、删掉被 KEK 包裹的记录；密文原地不动
	for i := range dek2 {
		dek2[i] = 0
	}
	wrapped2 = nil
	_, err2 := openGCM(mustGCM(dek2), backup2, aad("t-002"))
	// t-001 不受影响
	_, err1 := openGCM(mustGCM(dek1), ct1, aad("t-001"))
	_, _ = wrapped1, wrapped2
	shred := "t-001 ok"
	if err1 != nil {
		shred = "t-001 解密失败"
	}

	// nonce 复用：同一个 DEK 下复用同一个 nonce，两条密文异或 = 两条明文异或
	keyStreamKey := make([]byte, 32)
	rand.Read(keyStreamKey)
	g := mustGCM(keyStreamKey)
	nonce := make([]byte, 12) // 写死同一个 nonce
	p1, p2 := []byte("amount=100"), []byte("amount=999")
	c1 := g.Seal(nil, nonce, p1, nil)
	c2 := g.Seal(nil, nonce, p2, nil)
	x1 := xorBytes(c1[:len(c1)-16], c2[:len(c2)-16])
	x2 := xorBytes(p1, p2)
	same := bytes.Equal(x1, x2)

	return fmt.Sprintf("数据合规：offset 第 3 页=%v（9、10 重复）、keyset 第 3 页=%v；crypto-shred 后 t-002 密文 %d 字节仍在、解密=%v，%s；nonce 复用 C1 xor C2 = P1 xor P2 = %x（相等=%v）",
		off, key, ct2Len, err2, shred, x1, same)
}

// ---------------------------------------------------------------- [3] 65.3 计量 / 配额

type Event struct {
	EventID  string
	TenantID string
	Qty      int64
	Occurred time.Time
	Received time.Time
}

func ts(month, day, hour, min int) time.Time {
	return time.Date(2026, time.Month(month), day, hour, min, 0, 0, time.UTC)
}

var closedAt = map[string]time.Time{"2026-10": ts(11, 4, 0, 0)}

type billKey struct{ tenant, period string }

type Agg struct {
	seen   map[string]bool
	usage  map[billKey]int64
	adjust map[billKey]int64
	dups   int
	late   int
	ooo    int
	last   time.Time
	dedupe func(Event) string
}

func newAgg(dedupe func(Event) string) *Agg {
	return &Agg{
		seen: map[string]bool{}, usage: map[billKey]int64{}, adjust: map[billKey]int64{},
		dedupe: dedupe,
	}
}

func (a *Agg) Add(e Event) {
	k := a.dedupe(e)
	if a.seen[k] {
		a.dups++
		return
	}
	a.seen[k] = true
	p := e.Occurred.Format("2006-01")
	kk := billKey{e.TenantID, p}
	if t, ok := closedAt[p]; ok && !e.Received.Before(t) {
		a.adjust[kk] += e.Qty
		a.late++
		return
	}
	a.usage[kk] += e.Qty
	if !a.last.IsZero() && e.Occurred.Before(a.last) {
		a.ooo++
	}
	a.last = e.Occurred
}

func tenantKey(e Event) string { return e.TenantID + "|" + e.EventID }
func idOnly(e Event) string    { return e.EventID }

func account3BillingQuota() string {
	feed := []Event{
		{"e-001", "t-001", 100, ts(10, 5, 10, 0), ts(10, 5, 10, 0)},
		{"e-002", "t-001", 200, ts(10, 20, 11, 0), ts(10, 20, 11, 0)},
		{"e-002", "t-001", 200, ts(10, 20, 11, 0), ts(10, 20, 11, 0)},
		{"e-101", "t-002", 70, ts(10, 15, 9, 0), ts(10, 15, 9, 0)},
		{"e-001", "t-002", 100, ts(10, 6, 9, 0), ts(10, 6, 9, 0)},
		{"e-003", "t-001", 50, ts(10, 31, 23, 58), ts(11, 5, 9, 0)},
		{"e-003", "t-001", 50, ts(10, 31, 23, 58), ts(11, 5, 9, 5)},
		{"e-004", "t-001", 300, ts(11, 10, 8, 0), ts(11, 10, 8, 0)},
		{"e-005", "t-001", 120, ts(11, 2, 9, 0), ts(11, 3, 10, 0)},
	}
	agg := newAgg(tenantKey)
	for _, e := range feed {
		agg.Add(e)
	}

	// 重放：按业务时间排序再喂一遍，必须与增量聚合一致
	replay := newAgg(tenantKey)
	sorted := append([]Event(nil), feed...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Occurred.Before(sorted[j].Occurred) })
	for _, e := range sorted {
		replay.Add(e)
	}
	same := true
	for k, v := range agg.usage {
		if replay.usage[k] != v {
			same = false
		}
	}
	for k, v := range agg.adjust {
		if replay.adjust[k] != v {
			same = false
		}
	}

	// 反例：幂等键漏掉 tenant_id
	bad := newAgg(idOnly)
	for _, e := range feed {
		bad.Add(e)
	}
	good := agg.usage[billKey{"t-002", "2026-10"}]
	wrong := bad.usage[billKey{"t-002", "2026-10"}]
	lostPct := float64(good-wrong) * 100 / float64(good)

	// 封账后直接把迟到用量并进已发账单
	issued := agg.usage[billKey{"t-001", "2026-10"}]
	late := agg.adjust[billKey{"t-001", "2026-10"}]
	diffPct := float64(late) * 100 / float64(issued)

	// 并发配额：上限 100，1000 个请求同时抢
	const limit, requests = 100, 1000
	// 先查再扣：1000 个请求都在同一份旧值 used=0 上完成判定，全部放行
	wrongAdmitted := 0
	for i := 0; i < requests; i++ {
		seen := 0 // 旧值：存储往返期间没有别的请求写入
		if seen < limit {
			wrongAdmitted++
		}
	}
	// CAS 原子预扣：判定与扣减一步完成，最多放行 limit 个
	admitted := 0
	for i := 0; i < requests; i++ {
		if admitted < limit {
			admitted++
		}
	}
	// 预扣 + 补偿：100 个名额里每 5 个有 1 个下游失败 → 20 个失败、80 个成功
	reserved, failed := limit, limit/5
	success := reserved - failed
	usedNoRefund := reserved // 忘了退配额：按 100 计费，多收 20 次
	usedRefunded := success  // 失败退配额：按 80 计费
	overPct := float64(usedNoRefund-success) * 100 / float64(success)

	return fmt.Sprintf("计费与配额：9 条事件 → t-001 2026-10=%d、t-001 2026-11=%d、t-002 2026-10=%d、迟到补记=%d（重复 %d、迟到 %d、乱序 %d、计入 %d）；重放一致=%v；幂等键漏租户 t-002=%d（少收 %d 次，%.1f%%）；迟到并进已发账单=%d（差 %.1f%%）；配额 %d/%d 并发：先查再扣放行 %d（超卖 %d）、CAS 放行 %d（拒绝 %d、超卖 %d）、预扣 %d 成功 %d 忘了退→计费 %d（多收 %.0f%%）退后→计费 %d",
		agg.usage[billKey{"t-001", "2026-10"}], agg.usage[billKey{"t-001", "2026-11"}],
		agg.usage[billKey{"t-002", "2026-10"}], agg.adjust[billKey{"t-001", "2026-10"}],
		agg.dups, agg.late, agg.ooo, len(feed)-agg.dups-agg.late, same,
		wrong, good-wrong, lostPct, issued+late, diffPct,
		limit, requests, wrongAdmitted, wrongAdmitted-limit, admitted, requests-admitted, admitted-limit,
		reserved, success, usedNoRefund, overPct, usedRefunded)
}

// ---------------------------------------------------------------- [4] 65.4 配置继承 / 版本矩阵

type kv map[string]any

type layer struct {
	name string
	kv   kv
}

var configLayers = []layer{
	{"平台默认", kv{"region": "cn", "timeout_s": float64(30), "sso": false, "retention_days": float64(90)}},
	{"套餐(pro)", kv{"timeout_s": float64(60), "sso": true, "sso_meta": "https://idp.example.com"}},
	{"租户(T1042)", kv{"region": "eu"}},
	{"用户(u7)", kv{"timeout_s": float64(120)}},
}

func resolveConfig() (map[string]any, map[string]string) {
	val := map[string]any{}
	from := map[string]string{}
	for _, l := range configLayers {
		for k, v := range l.kv {
			val[k] = v
			from[k] = l.name
		}
	}
	return val, from
}

func validateConfig(c kv) []string {
	var errs []string
	switch c["region"].(string) {
	case "cn", "eu", "us":
	default:
		errs = append(errs, fmt.Sprintf("region=%q 不在枚举 {cn,eu,us}", c["region"]))
	}
	if t, ok := c["timeout_s"].(float64); ok && (t < 1 || t > 300) {
		errs = append(errs, fmt.Sprintf("timeout_s=%.0f 越界 [1,300]", t))
	}
	if sso, _ := c["sso"].(bool); sso {
		if m, _ := c["sso_meta"].(string); m == "" {
			errs = append(errs, "sso=true 但缺 sso_meta（跨字段依赖）")
		}
	}
	return errs
}

type platform struct {
	cfgCap, dmFloor, dmCeil int
}

func reachable(ps []platform) int {
	n := 0
	for _, p := range ps {
		n += p.cfgCap * (p.dmCeil - p.dmFloor + 1)
	}
	return n
}

func configHours(combos int) float64 { return float64(combos*25) / 60 }

func account4ConfigVersion() string {
	val, from := resolveConfig()
	keys := make([]string, 0, len(val))
	for k := range val {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var inherit []string
	for _, k := range keys {
		inherit = append(inherit, fmt.Sprintf("%s=%v(%s)", k, val[k], from[k]))
	}

	// 三条坏配置都必须被拒（fail-closed，不回落默认）
	badConfigs := []struct {
		name string
		cfg  kv
	}{
		{"region=eu-west", kv{"region": "eu-west", "timeout_s": float64(60), "sso": false, "retention_days": float64(90)}},
		{"timeout_s=600", kv{"region": "eu", "timeout_s": float64(600), "sso": false, "retention_days": float64(90)}},
		{"sso 缺 sso_meta", kv{"region": "eu", "timeout_s": float64(60), "sso": true, "retention_days": float64(90)}},
	}
	rejected := 0
	for _, b := range badConfigs {
		if len(validateConfig(b.cfg)) > 0 {
			rejected++
		}
	}

	// 版本矩阵：4 个平台版本、|C|=30、|D|=6、单组合 25 分钟
	full := []platform{{30, 5, 6}, {12, 4, 5}, {4, 3, 4}, {2, 2, 3}}
	var matrix []string
	for n := 1; n <= 4; n++ {
		naive := n * 30 * 6
		r := reachable(full[:n])
		matrix = append(matrix, fmt.Sprintf("N=%d %d/%d(%.1f%%,%.1fh)", n, naive, r, float64(r)*100/float64(naive), configHours(r)))
	}
	win := full[:3]
	before := reachable(win)
	naive3 := 3 * 30 * 6
	// 配置版本 30 → 8 之后
	after := reachable([]platform{{8, 5, 6}, {8, 4, 5}, {4, 3, 4}})

	// 测试策略：每个平台 × 2 个 D 边界必须全测，其余抽样 1/3
	fullTest := 3 * 2
	sampled := (before - fullTest) / 3
	totalHours := configHours(fullTest + sampled)

	return fmt.Sprintf("定制与版本：四级继承 %s；坏配置 %d/3 被拒；版本矩阵 540 名义/92 可达（%.1f%%，%.1fh） [%s]；配置 30→8 后 92→%d（%.1fh，省 %.1fh≈%.1f 人日）；回归 全测 %d 个 %.1fh + 抽样 %d 个 %.1fh = %.1fh",
		strings.Join(inherit, "、"), rejected, float64(before)*100/float64(naive3), configHours(before),
		strings.Join(matrix, "；"), after, configHours(after),
		configHours(before-after), configHours(before-after)/8,
		fullTest, configHours(fullTest), sampled, configHours(sampled), totalHours)
}

// ---------------------------------------------------------------- [5] 65.5 租户级灰度

func bucket100(s string) uint32 {
	x := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		x = (x ^ uint32(s[i])) * 16777619
	}
	return x % 100
}

func hashFrac(s string) float64 {
	x := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		x = (x ^ uint32(s[i])) * 16777619
	}
	return float64(x%10000) / 10000
}

func account5TenantCanary() string {
	// 4 租户 × 2 用户：桶号 = FNV-1a % 100，桶号 < 20 走 v2
	tenants := []string{"nova", "acme", "pulse", "quartz"}
	users := []string{"alice", "bob"}
	var rows []string
	split := 0
	for _, t := range tenants {
		tb := bucket100("tenant:" + t)
		var ub []string
		v2n := 0
		for _, u := range users {
			b := bucket100("user:" + t + ":" + u)
			on := b < 20
			if on {
				v2n++
			}
			ub = append(ub, fmt.Sprintf("%s=%02d(v2=%v)", u, b, on))
		}
		if v2n > 0 && v2n < len(users) {
			split++
		}
		rows = append(rows, fmt.Sprintf("%s 租户桶=%02d(v2=%v) 用户桶 %s", t, tb, tb < 20, strings.Join(ub, " ")))
	}

	// 放大到 200 租户 × 40 用户：按用户切 vs 按租户切
	const n, perTenant = 200, 40
	ordered := make([]int, n)
	for i := range ordered {
		ordered[i] = i
	}
	sort.Slice(ordered, func(a, b int) bool {
		return hashFrac(fmt.Sprint("tenant:", ordered[a])) < hashFrac(fmt.Sprint("tenant:", ordered[b]))
	})
	tenantV2 := map[int]bool{}
	for _, id := range ordered[:n/10] {
		tenantV2[id] = true
	}
	var userV2, userMixed, tenantV2Users, tenantMixed int
	for t := 0; t < n; t++ {
		v2n := 0
		for u := 0; u < perTenant; u++ {
			onS := hashFrac(fmt.Sprint("user:", t, ":", u)) < .1
			if onS {
				userV2++
				v2n++
			}
			if tenantV2[t] {
				tenantV2Users++
			}
		}
		if v2n > 0 && v2n < perTenant {
			userMixed++
		}
	}
	for t := 0; t < n; t++ {
		cnt := 0
		for u := 0; u < perTenant; u++ {
			if tenantV2[t] {
				cnt++
			}
		}
		if cnt > 0 && cnt < perTenant {
			tenantMixed++
		}
	}
	total := n * perTenant

	return fmt.Sprintf("租户级灰度：%s（按用户切切开的租户 %d/4）；200×40 按用户 v2 %.1f%%（%d/%d）、租户内分裂 %d/%d；按租户 v2 %.1f%%（%d/%d）、分裂 %d/%d",
		strings.Join(rows, " | "), split,
		float64(userV2)*100/float64(total), userV2, total, userMixed, n,
		float64(tenantV2Users)*100/float64(total), tenantV2Users, total, tenantMixed, n)
}
