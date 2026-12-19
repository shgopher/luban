// 72.8 区域内容与法律合规 · 原理版：纯 Go 标准库，不连数据库。
// 跑两件事：按「法域 + 内容标签 + 年龄 + 同意」做准入判定；下架工单的状态机与 SLA。
package main

import (
	"fmt"
	"time"
)

type content struct {
	id        string
	ageRating int
	tags      []string
	dataClass string // public / personal
}

var contents = map[string]content{
	"C-100": {"C-100", 18, []string{"adult"}, "public"},
	"C-200": {"C-200", 0, []string{"gambling"}, "public"},
	"C-300": {"C-300", 0, nil, "public"},
	"C-400": {"C-400", 0, nil, "personal"},
	"C-500": {"C-500", 13, nil, "public"},
	"C-600": {"C-600", 0, nil, "public"},
}

// 示例用的地区代码与名单是虚构的；真实上线时以官方制裁/管制清单为准。
var sanctionRegions = map[string]bool{"SAN-01": true, "SAN-02": true}
var regionBlock = map[string]map[string]bool{"US-UT": {"gambling": true}}
var ageRule = map[string][2]int{ // region -> {minAge, parentalConsentBelow}
	"DE": {16, 16}, "US": {13, 13}, "JP": {18, 18},
}
var adequate = map[string]bool{"DE": true, "FR": true, "JP": true}

func has(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

type decision struct {
	effect string
	reason string
}

// 已生效的限制：key = contentID + "/" + region
var restricted = map[string]bool{}

// evaluateAccess 返回 allow / deny。mode=observe 时不真拦，只记「本该拒绝」用于灰度回滚。
func evaluateAccess(c content, region string, age int, consent, parental bool, mode string) decision {
	deny := func(reason string) decision {
		if mode == "observe" {
			return decision{"allow", "observe: would deny (" + reason + ")"}
		}
		return decision{"deny", reason}
	}
	if sanctionRegions[region] {
		return deny("sanctions:" + region)
	}
	for tag := range regionBlock[region] {
		if has(c.tags, tag) {
			return deny("region_block:" + tag)
		}
	}
	if restricted[c.id+"/"+region] {
		return deny("takedown")
	}
	if rule, ok := ageRule[region]; ok && age < rule[0] {
		if age < rule[1] && parental {
			// 家长同意放行
		} else {
			return deny(fmt.Sprintf("minor_age:%d", rule[0]))
		}
	}
	if c.dataClass == "personal" && !adequate[region] && !consent {
		return deny("data_localization")
	}
	return decision{"allow", "ok"}
}

type ticket struct {
	id        string
	contentID string
	region    string
	state     string
	received  time.Time
	due       time.Time
	history   []string
}

var transitions = map[string]map[string]string{
	"received":           {"validate": "validated", "reject": "rejected"},
	"validated":          {"preserve_evidence": "evidence_preserved", "reject": "rejected"},
	"evidence_preserved": {"restrict": "restricted"},
	"restricted":         {"notify": "notified"},
	"notified":           {"appeal": "appeal_open"},
	"appeal_open":        {"start_review": "under_review"},
	"under_review":       {"restore": "restored", "uphold": "upheld"},
}

func (t *ticket) move(event string, at time.Time) bool {
	to, ok := transitions[t.state][event]
	if !ok {
		fmt.Printf("  %s %s 拒：状态 %s 不允许事件 %s\n", at.Format("15:04"), t.id, t.state, event)
		return false
	}
	t.history = append(t.history, t.state+"->"+to)
	t.state = to
	if event == "restrict" {
		restricted[t.contentID+"/"+t.region] = true
	}
	if event == "restore" {
		delete(restricted, t.contentID+"/"+t.region)
	}
	fmt.Printf("  %s %s %s（%s）\n", at.Format("01-02 15:04"), t.id, to, event)
	return true
}

func (t *ticket) overdue(now time.Time) bool {
	return now.After(t.due) && t.state != "restricted" && t.state != "notified" &&
		t.state != "restored" && t.state != "upheld" && t.state != "rejected"
}

func main() {
	fmt.Println("== 1. 区域内容准入：6 个判定 ==")
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		id, region string
		age        int
		consent    bool
		parental   bool
	}{
		{"C-100", "DE", 15, false, false}, // 成人内容、德国最小 16 岁 → 拒
		{"C-100", "DE", 17, false, false}, // 17 岁 → 放
		{"C-200", "US-UT", 25, false, false},
		{"C-200", "US-NY", 25, false, false},
		{"C-300", "SAN-01", 25, false, false},
		{"C-400", "US", 25, false, false},
		{"C-400", "US", 25, true, false},
		{"C-500", "US", 11, false, false},
		{"C-500", "US", 11, false, true},
	}
	for _, tc := range cases {
		d := evaluateAccess(contents[tc.id], tc.region, tc.age, tc.consent, tc.parental, "enforce")
		fmt.Printf("  %s region=%s age=%d consent=%v parental=%v → %s (%s)\n",
			tc.id, tc.region, tc.age, tc.consent, tc.parental, d.effect, d.reason)
	}

	fmt.Println("== 2. 下架流程：收到 → 核验 → 存证 → 限制 → 通知 → 申诉 → 恢复 ==")
	t := &ticket{id: "TK-001", contentID: "C-600", region: "DE", state: "received", received: base, due: base.Add(24 * time.Hour)}
	fmt.Printf("  收到 %s due=%s\n", t.id, t.due.Format("01-02 15:04"))
	t.move("validate", base.Add(1*time.Hour))
	t.move("preserve_evidence", base.Add(2*time.Hour))
	t.move("restrict", base.Add(6*time.Hour))
	t.move("notify", base.Add(6*time.Hour+5*time.Minute))
	t.move("validated", base.Add(7*time.Hour)) // 非法迁移：restricted 不能回 validated
	fmt.Printf("  限制期间 C-600/DE 判定：")
	d := evaluateAccess(contents["C-600"], "DE", 25, false, false, "enforce")
	fmt.Printf("%s (%s)\n", d.effect, d.reason)
	t.move("appeal", base.Add(24*time.Hour))
	t.move("start_review", base.Add(25*time.Hour))
	t.move("restore", base.Add(30*time.Hour))
	d = evaluateAccess(contents["C-600"], "DE", 25, false, false, "enforce")
	fmt.Printf("  恢复后 C-600/DE 判定：%s (%s)\n", d.effect, d.reason)
	fmt.Printf("  历史：%v\n", t.history)

	fmt.Println("== 3. SLA：超过 24 小时仍未处置 → overdue ==")
	t2 := &ticket{id: "TK-002", state: "validated", received: base, due: base.Add(24 * time.Hour)}
	fmt.Printf("  TK-002 在 %s 检查 overdue=%v\n", base.Add(30*time.Hour).Format("01-02 15:04"), t2.overdue(base.Add(30*time.Hour)))

	fmt.Println("== 4. 可退开关：policy mode enforce → observe（只记不拦）==")
	d = evaluateAccess(contents["C-100"], "DE", 15, false, false, "observe")
	fmt.Printf("  C-100/DE age=15 observe → %s (%s)\n", d.effect, d.reason)
}
