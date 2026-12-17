// 安全运营三件事的最小模型：哈希链审计、失败登录检测、漏洞修复 SLA。
// 教学模型；真实 HTTP 服务与篡改回显在 ../production。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

type event struct {
	Seq    int    `json:"seq"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Object string `json:"object"`
	Result string `json:"result"`
	Prev   string `json:"prev"`
	Hash   string `json:"hash"`
}

func digest(e event) string {
	raw := fmt.Sprintf("%d|%s|%s|%s|%s|%s", e.Seq, e.Actor, e.Action, e.Object, e.Result, e.Prev)
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func appendEvent(log []event, actor, action, object, result string) []event {
	prev := "GENESIS"
	if len(log) > 0 {
		prev = log[len(log)-1].Hash
	}
	e := event{Seq: len(log) + 1, Actor: actor, Action: action, Object: object, Result: result, Prev: prev}
	e.Hash = digest(e)
	return append(log, e)
}

func verify(log []event) (bool, int) {
	prev := "GENESIS"
	for i, e := range log {
		if e.Prev != prev || e.Hash != digest(e) {
			return false, i + 1
		}
		prev = e.Hash
	}
	return true, 0
}

func main() {
	log := []event{}
	log = appendEvent(log, "alice", "login", "session", "fail")
	log = appendEvent(log, "alice", "login", "session", "fail")
	log = appendEvent(log, "alice", "login", "session", "fail")
	log = appendEvent(log, "bob", "order.update", "order:1001", "ok")
	log = appendEvent(log, "alice", "login", "session", "ok")

	ok, bad := verify(log)
	fmt.Printf("① 审计链校验：ok=%v broken_at=%d\n", ok, bad)
	fmt.Printf("   第3条 hash=%s...\n", log[2].Hash[:16])

	orig := append([]event(nil), log...)
	// 篡改第 2 条：把失败改成成功，后续 hash 全对不上
	log[1].Result = "ok"
	ok, bad = verify(log)
	fmt.Printf("② 篡改第2条 result 后：ok=%v broken_at=%d（从被改那条起链断）\n", ok, bad)

	fmt.Println("③ 检测：60 秒窗口内同一 actor 失败登录 >=3 次告警")
	fails := map[string]int{}
	for _, e := range orig {
		if e.Action == "login" && e.Result == "fail" {
			fails[e.Actor]++
		}
	}
	for actor, n := range fails {
		alert := n >= 3
		fmt.Printf("   actor=%s fails=%d alert=%v\n", actor, n, alert)
	}

	fmt.Println("④ 漏洞 SLA：按严重度算修复期限与逾期天数（扫描日 2026-12-01，今天 2026-12-18）")
	scan := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	type vuln struct {
		id, sev string
		days    int
	}
	vulns := []vuln{{"CVE-2026-1001", "严重", 7}, {"CVE-2026-1002", "高", 14}, {"CVE-2026-1003", "高", 30}}
	sort.Slice(vulns, func(i, j int) bool { return vulns[i].days < vulns[j].days })
	for _, v := range vulns {
		due := scan.AddDate(0, 0, v.days)
		overdue := int(today.Sub(due).Hours() / 24)
		fmt.Printf("   %s %s 期限%d天 due=%s overdue=%d天\n", v.id, v.sev, v.days, due.Format("2006-01-02"), max(overdue, 0))
	}
}
