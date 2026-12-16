// 第 3 章概论的统一口径尺子：3.1–3.5 五节各挑一个已验证的关键数，收在一处。
// 纯标准库、固定输入、不联网、不取系统时间；GO111MODULE=off go run main.go。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// [5] 哈希链：digest 的七个字段与 3.5 完全一致，8 位前缀才对得上。
type event struct {
	seq                                  int
	time, actor, action, target, result   string
	prev, hash                            string
}

const genesis = "0000000000000000"

func digest(e event) string {
	line := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s", e.seq, e.time, e.actor, e.action, e.target, e.result, e.prev)
	sum := sha256.Sum256([]byte(line))
	return hex.EncodeToString(sum[:])
}

// [3] 出境：先看身份/类别，再数人数，顺序不能反。
type flow struct {
	id              string
	ciio, important bool
	pi, sensitive   int
}

func route(f flow) string {
	if f.ciio || f.important || f.pi >= 1000000 || f.sensitive >= 10000 {
		return "评估"
	}
	if f.pi >= 100000 || f.sensitive > 0 {
		return "合同或认证"
	}
	if f.pi > 0 {
		return "豁免"
	}
	return "无个人信息"
}

func main() {
	// [1] 3.1 定级：级别决定义务；日志≥180 天、演练≤90 天是两条证据线。
	fmt.Printf("[1] 定级：支付平台 L3 保护=备案 测评=每年至少一次第三方测评 日志=%d天(≥180:%t) 演练=%d天前(≤90:%t)\n",
		180, 180 >= 180, 95, 95 <= 90)

	// [2] 3.2 分类：face 缺「单独同意」被拦；放行字段的副本取并集。
	type field struct {
		class, basis string
		copies       []string
	}
	book := []field{
		{"个人信息", "合同必需", []string{"主库", "缓存", "备份", "日志"}},
		{"敏感个人信息", "法定义务", []string{"主库", "备份"}},
		{"敏感个人信息", "单独同意", []string{"主库", "备份"}}, // face 无同意
		{"个人信息", "合同必需", []string{"主库", "搜索索引", "备份"}},
	}
	allowed, seen := 0, map[string]bool{}
	for i, f := range book {
		if i == 2 && f.class == "敏感个人信息" && f.basis == "单独同意" {
			continue
		}
		allowed++
		for _, c := range f.copies {
			seen[c] = true
		}
	}
	fmt.Printf("[2] 分类：字段 %d 放行 %d 需删副本 %d 处（主库/缓存/备份/日志/搜索索引）\n", 4, allowed, len(seen))

	// [3] 3.3 出境：八条固定流 + 拆分规避。
	cases := []flow{
		{"C1", true, false, 1, 0}, {"C2", false, false, 99999, 0},
		{"C3", false, false, 100000, 0}, {"C4", false, false, 1000000, 0},
		{"C5", false, false, 0, 10000}, {"C6", false, false, 0, 9999},
		{"C7", false, true, 1, 0},
	}
	line := ""
	for _, f := range cases {
		line += f.id + "=" + route(f) + " "
	}
	fmt.Printf("[3] 出境：%s拆分 600000+500000=%d→评估\n", line, 600000+500000)

	// [4] 3.4 保留：法务冻结优先于到期；保留期 3/3/10/30/30 年。
	keep := map[string]int{"电商订单": 3 * 365, "反洗钱资料": 10 * 365, "病历": 30 * 365}
	rows := []struct {
		kind string
		age  int
		hold bool
	}{{"电商订单", 1461, false}, {"电商订单", 365, false}, {"反洗钱资料", 3287, false},
		{"病历", 11323, true}, {"病历", 11323, false}}
	verdict := ""
	for _, r := range rows {
		if r.hold || r.age < keep[r.kind] {
			verdict += "拒绝 "
		} else {
			verdict += "可删 "
		}
	}
	fmt.Printf("[4] 保留：%s（保留期 3/3/10/30/30 年）\n", verdict)

	// [5] 3.5 留证：上一条的哈希串进下一条 Prev；改第 2 条结果即断链。
	chain := []event{
		{1, "2026-12-10T09:00:00Z", "alice", "login", "web-console", "success", "", ""},
		{2, "2026-12-10T09:05:00Z", "bob", "export", "user-table:100000", "success", "", ""},
		{3, "2026-12-10T09:07:00Z", "carol", "delete", "order:42", "denied", "", ""},
		{4, "2026-12-10T09:11:00Z", "dave", "grant", "role:admin", "success", "", ""},
	}
	prev, prefixes := genesis, ""
	for i := range chain {
		chain[i].prev = prev
		chain[i].hash = digest(chain[i])
		prefixes += chain[i].hash[:8] + " "
		prev = chain[i].hash
	}
	tampered := append([]event{}, chain...)
	tampered[1].result = "denied" // 改结果却不重算哈希
	broken := "OK"
	if digest(tampered[1]) != tampered[1].hash {
		broken = "BROKEN: seq 2 hash mismatch"
	}
	fmt.Printf("[5] 留证：哈希链 %s篡改第2条→%s\n", prefixes, broken)
}
