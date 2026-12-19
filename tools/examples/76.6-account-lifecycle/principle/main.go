package main

import (
	"fmt"
	"strings"
	"time"
)

// 演示口径：金额单位是分（1 元 = 100 分）；所有时间都是固定输入，不读系统时钟。
const (
	layout     = "2006-01-02T15:04"
	coolingMax = int64(500_000) // 信息变更后 24 小时冷静期：单笔与日累计都降到 5000.00 元
)

type limit struct{ single, day int64 }

var tiers = map[string]limit{
	"L1": {1_000_000, 5_000_000},  // 单笔 1 万、日 5 万
	"L2": {5_000_000, 20_000_000}, // 单笔 5 万、日 20 万
}

type account struct {
	no         string
	cust       string
	state      string // PENDING / ACTIVE / FROZEN / DORMANT / CLOSED
	kyc        string // INIT / VERIFIED / REJECTED
	tier       string
	balance    int64
	dayUsed    int64
	dayDate    string
	coolingEnd string
	lastActive string
}

type bank struct {
	accts       map[string]*account
	byIDNo      map[string]string // 证件号 -> 未销户账户号（一人一户）
	reqs        map[string]string // 请求号 -> 首次处理结果
	freezeOpen  map[string]bool   // 冻结单号 -> 是否仍冻结
	events      []string
	acctSeq     int
	changeSeq   int
	phone       map[string]string // 客户号 -> 手机号
	changeStore map[string]string // 请求号 -> 变更单号
}

func newBank() *bank {
	return &bank{
		accts:       map[string]*account{},
		byIDNo:      map[string]string{},
		reqs:        map[string]string{},
		freezeOpen:  map[string]bool{},
		phone:       map[string]string{},
		changeStore: map[string]string{},
	}
}

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }

func parse(s string) time.Time {
	t, err := time.Parse(layout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func (b *bank) addEvent(at, no, action, from, to, detail string) {
	b.events = append(b.events, fmt.Sprintf("%s %-8s %s→%s %s", at, no, from, to, detail))
}

// apply 开户申请：同一请求号幂等；同一证件已有未销户账户则拒绝。
func (b *bank) apply(cust, idNo, req, at string) string {
	if r, ok := b.reqs[req]; ok {
		return fmt.Sprintf("%s apply %s 幂等：req=%s 已处理（%s），不新建", at, cust, req, r)
	}
	if no, ok := b.byIDNo[idNo]; ok {
		a := b.accts[no]
		if a.state != "CLOSED" {
			return fmt.Sprintf("%s apply %s 拒绝：DUPLICATE_ID，证件 %s 已有未销户账户 %s（state=%s）", at, cust, idNo, no, a.state)
		}
	}
	b.acctSeq++
	no := fmt.Sprintf("ACC-%04d", b.acctSeq)
	b.accts[no] = &account{no: no, cust: cust, state: "PENDING", kyc: "INIT", tier: "-"}
	b.byIDNo[idNo] = no
	b.reqs[req] = no
	b.addEvent(at, no, "apply", "NEW", "PENDING", "cust="+cust)
	return fmt.Sprintf("%s apply %-8s 新建 → PENDING（kyc=INIT）", at, no)
}

func (b *bank) reviewKYC(no, result, tier, at string) string {
	a := b.accts[no]
	if a.state != "PENDING" {
		return fmt.Sprintf("%s kyc %s 拒绝：只有 PENDING 能做 KYC（当前 %s）", at, no, a.state)
	}
	if result == "REJECT" {
		a.kyc = "REJECTED"
		b.addEvent(at, no, "kyc", "PENDING", "PENDING", "result=REJECTED")
		return fmt.Sprintf("%s kyc %-8s 结果 REJECTED（证件过期），仍为 PENDING，不能激活", at, no)
	}
	a.kyc = "VERIFIED"
	a.tier = tier
	b.addEvent(at, no, "kyc", "PENDING", "PENDING", "result=VERIFIED tier="+tier)
	return fmt.Sprintf("%s kyc %-8s 结果 VERIFIED，等级 %s", at, no, tier)
}

func (b *bank) activate(no, req, at string) string {
	a := b.accts[no]
	if r, ok := b.reqs[req]; ok {
		return fmt.Sprintf("%s activate %s 幂等：req=%s 已处理（%s）", at, no, req, r)
	}
	if a.state != "PENDING" {
		return fmt.Sprintf("%s activate %s 拒绝：当前 state=%s，只有 PENDING 能激活", at, no, a.state)
	}
	if a.kyc != "VERIFIED" {
		return fmt.Sprintf("%s activate %s 拒绝：KYC=%s，未通过实名不能激活", at, no, a.kyc)
	}
	a.state = "ACTIVE"
	b.reqs[req] = "ACTIVE"
	b.addEvent(at, no, "activate", "PENDING", "ACTIVE", "tier="+a.tier)
	return fmt.Sprintf("%s activate %-8s PENDING → ACTIVE（等级 %s，单笔 %s，日 %s）", at, no, a.tier, yuan(tiers[a.tier].single), yuan(tiers[a.tier].day))
}

func (b *bank) changePhone(no, newPhone, code, req, at string) string {
	if ch, ok := b.changeStore[req]; ok {
		return fmt.Sprintf("%s change_info 幂等：req=%s 已生成变更单 %s，不重复生效", at, req, ch)
	}
	a := b.accts[no]
	if code != "246810" {
		return fmt.Sprintf("%s change_info %s 拒绝：短信验证码错误", at, no)
	}
	if a.state != "ACTIVE" {
		return fmt.Sprintf("%s change_info %s 拒绝：当前 state=%s，只有 ACTIVE 可变更手机号", at, no, a.state)
	}
	b.changeSeq++
	ch := fmt.Sprintf("CHG-%04d", b.changeSeq)
	b.changeStore[req] = ch
	old := b.phone[a.cust]
	b.phone[a.cust] = newPhone
	a.coolingEnd = parse(at).Add(24 * time.Hour).Format(layout)
	a.lastActive = at[:10]
	b.reqs[req] = ch
	b.addEvent(at, no, "change_phone", "ACTIVE", "ACTIVE", fmt.Sprintf("%s %s→%s cooling_until=%s", ch, old, newPhone, a.coolingEnd))
	return fmt.Sprintf("%s change_info %s %s：手机号 %s→%s，冷静期到 %s（期间单笔/日限 %s）",
		at, no, ch, old, newPhone, a.coolingEnd, yuan(coolingMax))
}

func (b *bank) limits(a *account, at string) (single, day int64) {
	l := tiers[a.tier]
	if a.coolingEnd != "" && parse(at).Before(parse(a.coolingEnd)) {
		if l.single > coolingMax {
			l.single = coolingMax
		}
		if l.day > coolingMax {
			l.day = coolingMax
		}
	}
	return l.single, l.day
}

func (b *bank) debit(no string, amt int64, req, at string) string {
	a := b.accts[no]
	if r, ok := b.reqs[req]; ok {
		return fmt.Sprintf("%s debit %s 幂等：req=%s 已处理（%s）", at, no, req, r)
	}
	if a.state != "ACTIVE" {
		return fmt.Sprintf("%s debit %-8s 拒绝：state=%s，不允许出账", at, no, a.state)
	}
	single, day := b.limits(a, at)
	used := a.dayUsed
	if a.dayDate != at[:10] {
		used = 0
	}
	if amt > single {
		return fmt.Sprintf("%s debit %-8s 拒绝：金额 %s > 单笔上限 %s（%s）", at, no, yuan(amt), yuan(single), b.limitNote(a, at))
	}
	if used+amt > day {
		return fmt.Sprintf("%s debit %-8s 拒绝：日累计 %s + %s > 日上限 %s", at, no, yuan(used), yuan(amt), yuan(day))
	}
	if a.balance < amt {
		return fmt.Sprintf("%s debit %-8s 拒绝：余额 %s < %s", at, no, yuan(a.balance), yuan(amt))
	}
	a.dayDate, a.dayUsed = at[:10], used+amt
	a.balance -= amt
	a.lastActive = at[:10]
	b.reqs[req] = "OK"
	b.addEvent(at, no, "debit", "ACTIVE", "ACTIVE", fmt.Sprintf("amt=%s balance=%s day_used=%s", yuan(amt), yuan(a.balance), yuan(a.dayUsed)))
	return fmt.Sprintf("%s debit %-8s 成功 %s → 余额 %s，日已用 %s", at, no, yuan(amt), yuan(a.balance), yuan(a.dayUsed))
}

func (b *bank) limitNote(a *account, at string) string {
	if a.coolingEnd != "" && parse(at).Before(parse(a.coolingEnd)) {
		return "信息变更冷静期内"
	}
	return "等级 " + a.tier
}

func (b *bank) credit(no string, amt int64, req, at string) string {
	a := b.accts[no]
	if r, ok := b.reqs[req]; ok {
		return fmt.Sprintf("%s credit %s 幂等：req=%s 已处理（%s）", at, no, req, r)
	}
	if a.state == "PENDING" || a.state == "CLOSED" {
		return fmt.Sprintf("%s credit %-8s 拒绝：state=%s，不允许入账", at, no, a.state)
	}
	a.balance += amt
	a.lastActive = at[:10]
	b.reqs[req] = "OK"
	b.addEvent(at, no, "credit", a.state, a.state, fmt.Sprintf("amt=%s balance=%s", yuan(amt), yuan(a.balance)))
	return fmt.Sprintf("%s credit %-8s 成功 %s → 余额 %s（state=%s，入账允许）", at, no, yuan(amt), yuan(a.balance), a.state)
}

func (b *bank) freeze(no, order, reason, at string) string {
	a := b.accts[no]
	if a.state != "ACTIVE" {
		return fmt.Sprintf("%s freeze %s 拒绝：当前 state=%s，只有 ACTIVE 能冻结", at, no, a.state)
	}
	b.freezeOpen[order] = true
	a.state = "FROZEN"
	b.addEvent(at, no, "freeze", "ACTIVE", "FROZEN", "order="+order+" reason="+reason)
	return fmt.Sprintf("%s freeze %-8s ACTIVE → FROZEN（%s，%s）", at, no, order, reason)
}

func (b *bank) unfreeze(no, order, at string) string {
	a := b.accts[no]
	if a.state != "FROZEN" || !b.freezeOpen[order] {
		return fmt.Sprintf("%s unfreeze %s 拒绝：state=%s 且冻结单 %s 不存在或已解", at, no, a.state, order)
	}
	b.freezeOpen[order] = false
	a.state = "ACTIVE"
	b.addEvent(at, no, "unfreeze", "FROZEN", "ACTIVE", "order="+order)
	return fmt.Sprintf("%s unfreeze %-8s FROZEN → ACTIVE（%s）", at, no, order)
}

func (b *bank) sleep(no, at string) string {
	a := b.accts[no]
	if a.state != "ACTIVE" {
		return fmt.Sprintf("%s sleep %s 拒绝：当前 state=%s", at, no, a.state)
	}
	last, _ := time.Parse("2006-01-02", a.lastActive)
	cur, _ := time.Parse("2006-01-02", at[:10])
	days := int(cur.Sub(last).Hours() / 24)
	if days < 365 {
		return fmt.Sprintf("%s sleep %-8s 拒绝：距最后动账 %s 只有 %d 天，未满 365 天", at, no, a.lastActive, days)
	}
	a.state = "DORMANT"
	b.addEvent(at, no, "sleep", "ACTIVE", "DORMANT", fmt.Sprintf("idle_days=%d", days))
	return fmt.Sprintf("%s sleep %-8s ACTIVE → DORMANT（%s 起 %d 天无交易）", at, no, a.lastActive, days)
}

func (b *bank) wake(no string, kycOK bool, at string) string {
	a := b.accts[no]
	if a.state != "DORMANT" {
		return fmt.Sprintf("%s wake %s 拒绝：当前 state=%s", at, no, a.state)
	}
	if !kycOK {
		return fmt.Sprintf("%s wake %s 拒绝：KYC 复核未通过，不能唤醒", at, no)
	}
	a.state = "ACTIVE"
	a.lastActive = at[:10]
	b.addEvent(at, no, "wake", "DORMANT", "ACTIVE", "kyc_recheck=OK")
	return fmt.Sprintf("%s wake %-8s DORMANT → ACTIVE（KYC 复核通过）", at, no)
}

func (b *bank) close(no, at string) string {
	a := b.accts[no]
	if a.state != "ACTIVE" && a.state != "DORMANT" {
		return fmt.Sprintf("%s close %s 拒绝：state=%s，只有 ACTIVE / DORMANT 能销户", at, no, a.state)
	}
	if a.balance != 0 {
		return fmt.Sprintf("%s close %-8s 拒绝：余额 %s ≠ 0，不能销户", at, no, yuan(a.balance))
	}
	a.state = "CLOSED"
	b.addEvent(at, no, "close", "ACTIVE", "CLOSED", "balance=0")
	return fmt.Sprintf("%s close %-8s → CLOSED（终态，余额 0）", at, no)
}

func main() {
	b := newBank()
	b.phone["C001"], b.phone["C002"], b.phone["C003"] = "13800001111", "13800001111", "13800003333"
	id1, id2, id3 := "ID-110101199001010011", "ID-110101199202020022", "ID-110101198503030033"

	fmt.Println("== 1) 开户：同请求幂等、同证件拒绝、KYC 未过不能激活 ==")
	fmt.Println(b.apply("C001", id1, "open-001", "2026-03-01T09:00"))
	fmt.Println(b.apply("C001", id1, "open-001", "2026-03-01T09:05"))
	fmt.Println(b.apply("C001", id1, "open-001b", "2026-03-01T09:10"))
	fmt.Println(b.activate("ACC-0001", "act-001", "2026-03-01T10:00"))
	fmt.Println(b.reviewKYC("ACC-0001", "PASS", "L2", "2026-03-01T10:30"))
	fmt.Println(b.activate("ACC-0001", "act-001", "2026-03-02T09:00"))
	fmt.Println(b.credit("ACC-0001", 1_000_000, "cr-001", "2026-03-05T09:00"))
	fmt.Println(b.apply("C002", id2, "open-002", "2026-03-05T09:00"))
	fmt.Println(b.reviewKYC("ACC-0002", "REJECT", "L1", "2026-03-05T10:00"))
	fmt.Println(b.activate("ACC-0002", "act-002", "2026-03-05T10:05"))
	fmt.Println(b.reviewKYC("ACC-0002", "PASS", "L1", "2026-03-06T09:00"))
	fmt.Println(b.activate("ACC-0002", "act-002", "2026-03-06T09:30"))
	fmt.Println(b.credit("ACC-0002", 1_000_000, "cr-002", "2026-03-06T10:00"))

	fmt.Println("== 2) 信息变更：验证码、24h 冷静期限额、请求幂等 ==")
	fmt.Println(b.changePhone("ACC-0002", "13900002222", "000000", "chg-001", "2026-04-01T09:00"))
	fmt.Println(b.changePhone("ACC-0002", "13900002222", "246810", "chg-001", "2026-04-01T09:00"))
	fmt.Println(b.changePhone("ACC-0002", "13900002222", "246810", "chg-001", "2026-04-01T09:02"))
	fmt.Println(b.debit("ACC-0002", 600_000, "db-001", "2026-04-01T10:00"))
	fmt.Println(b.debit("ACC-0002", 300_000, "db-002", "2026-04-01T11:00"))
	fmt.Println(b.debit("ACC-0002", 600_000, "db-003", "2026-04-02T09:30"))

	fmt.Println("== 3) 冻结：只收不付、冻结不能销户、解冻恢复 ==")
	fmt.Println(b.freeze("ACC-0002", "FZ-2026-01", "司法冻结", "2026-04-10T14:00"))
	fmt.Println(b.credit("ACC-0002", 50_000, "cr-003", "2026-04-11T10:00"))
	fmt.Println(b.debit("ACC-0002", 20_000, "db-004", "2026-04-11T11:00"))
	fmt.Println(b.close("ACC-0002", "2026-04-11T12:00"))
	fmt.Println(b.unfreeze("ACC-0002", "FZ-2026-01", "2026-04-15T10:00"))

	fmt.Println("== 4) 销户：余额必须为 0、终态拒绝复活、销户后可重开 ==")
	fmt.Println(b.close("ACC-0002", "2026-04-20T09:00"))
	fmt.Println(b.debit("ACC-0002", 150_000, "db-005", "2026-04-20T09:30"))
	fmt.Println(b.close("ACC-0002", "2026-04-20T10:00"))
	fmt.Println(b.activate("ACC-0002", "act-003", "2026-04-20T10:05"))
	fmt.Println(b.apply("C002", id2, "open-003", "2026-04-20T10:10"))

	fmt.Println("== 5) 休眠：满 365 天无交易才休眠、休眠只收不付、KYC 复核才能唤醒 ==")
	fmt.Println(b.apply("C003", id3, "open-004", "2025-05-01T09:00"))
	fmt.Println(b.reviewKYC("ACC-0004", "PASS", "L1", "2025-05-01T09:30"))
	fmt.Println(b.activate("ACC-0004", "act-004", "2025-05-01T10:00"))
	fmt.Println(b.credit("ACC-0004", 10_000, "cr-004", "2025-05-02T10:00"))
	fmt.Println(b.sleep("ACC-0004", "2026-05-01T09:00"))
	fmt.Println(b.sleep("ACC-0004", "2026-05-02T09:00"))
	fmt.Println(b.debit("ACC-0004", 2_000, "db-006", "2026-05-03T09:00"))
	fmt.Println(b.credit("ACC-0004", 5_000, "cr-005", "2026-05-03T10:00"))
	fmt.Println(b.wake("ACC-0004", false, "2026-05-04T09:00"))
	fmt.Println(b.wake("ACC-0004", true, "2026-05-05T09:00"))

	fmt.Println("== 汇总 ==")
	for _, no := range []string{"ACC-0001", "ACC-0002", "ACC-0003", "ACC-0004"} {
		a := b.accts[no]
		fmt.Printf("  %s state=%-7s kyc=%-8s tier=%-2s balance=%s\n", a.no, a.state, a.kyc, a.tier, yuan(a.balance))
	}
	fmt.Printf("  台账事件 %d 条（只追加）\n", len(b.events))
	fmt.Println("  台账明细：")
	for _, e := range b.events {
		fmt.Println("    " + strings.TrimSpace(e))
	}
}
