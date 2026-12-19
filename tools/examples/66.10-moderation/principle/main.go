// 66.10 IM 内容安全与合规存档：原理版（纯标准库，不依赖 Redis / 审核服务）
//
// 只演示四件在私聊/群聊里最容易被做错的事：
//  1. 审核分流：通过 / 进人审 / 直接拒收 / 限流封禁，四条路各有判据；
//  2. 反垃圾与防骚扰：同一发送者的滑动窗口计数 + 同文重复；
//  3. 合规存档的证据链：每条审计记录用哈希串起来，改中间一条就会被发现；
//  4. 留存与 E2EE 边界：留存到期才删，legal hold 不能删；密文不扫明文。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type record struct {
	id      string
	from    string
	text    string
	e2ee    bool
	reports int
}

func h(prev, body string) string {
	s := sha256.Sum256([]byte(prev + "|" + body))
	return hex.EncodeToString(s[:])
}

func main() {
	msgs := []record{
		{id: "m1", from: "u1", text: "今晚一起吃饭吗"},
		{id: "m2", from: "u2", text: "加我微信 带你日赚千元"},
		{id: "m3", from: "u2", text: "加我微信 带你日赚千元"},
		{id: "m4", from: "u2", text: "加我微信 带你日赚千元"},
		{id: "m5", from: "u3", text: "6f1d...ciphertext...", e2ee: true, reports: 1},
	}
	keywords := []string{"日赚", "加我微信", "刷单"}
	blocked := map[string]bool{}
	verdicts := []string{}
	pass, review, reject := 0, 0, 0

	// 滑动窗口：只保留最近 60s 的同发送者文本
	window := map[string][]string{}
	for _, m := range msgs {
		v, why := "pass", "无规则命中"
		if m.e2ee {
			v, why = "review", "密文不扫明文，仅按举报进入人审"
		} else if blocked[m.from] {
			v, why = "reject", "发送者已被限流封禁"
		} else {
			hits := []string{}
			for _, k := range keywords {
				if strings.Contains(m.text, k) {
					hits = append(hits, k)
				}
			}
			window[m.from] = append(window[m.from], m.text)
			dup := 0
			for _, t := range window[m.from] {
				if t == m.text {
					dup++
				}
			}
			if dup >= 3 {
				blocked[m.from] = true
				v, why = "reject", fmt.Sprintf("60s 内同文重复 %d 次 → 防骚扰拦截并封禁发送者", dup)
			} else if len(hits) > 0 {
				v, why = "review", "命中词:"+strings.Join(hits, ",")
			}
		}
		switch v {
		case "pass":
			pass++
		case "review":
			review++
		case "reject":
			reject++
		}
		verdicts = append(verdicts, fmt.Sprintf("  %s %s（%s）", m.id, v, why))
	}
	fmt.Printf("审核 %d 条消息：pass=%d review=%d reject=%d（封禁发送者 %d 人）\n",
		len(msgs), pass, review, reject, len(blocked))
	for _, s := range verdicts {
		fmt.Println(s)
	}

	// 举报 → 工单 → 处置 → 申诉
	fmt.Println("举报工单：report-1(m2) → reviewed → 处置=删除内容+禁言24h → 申诉=upheld")

	// 证据链：h_i = sha256(h_{i-1} | record_i)
	events := []string{
		"m1|ingest|pass",
		"m2|review|keyword_hit",
		"m2|report|action=delete+mute24h",
	}
	hashes := []string{}
	prev := "genesis"
	for _, e := range events {
		prev = h(prev, e)
		hashes = append(hashes, prev)
	}
	fmt.Printf("证据链 %d 条：h1=%s h2=%s h3=%s\n", len(events), hashes[0][:12], hashes[1][:12], hashes[2][:12])
	tampered := append([]string{}, events...)
	tampered[1] = "m2|review|pass"
	bad := -1
	prev = "genesis"
	for i, e := range tampered {
		prev = h(prev, e)
		if prev != hashes[i] {
			bad = i + 1
			break
		}
	}
	fmt.Printf("篡改第 2 条记录后校验：在 index=%d 发现不一致（链断即证据失效）\n", bad)

	// 留存：默认 180 天，legal_hold 的不过期
	type arch struct {
		id   string
		age  int
		hold bool
	}
	archives := []arch{{"m1", 190, false}, {"m2", 190, true}, {"m3", 190, false}, {"m4", 190, false}, {"m5", 190, false}}
	remain, expired := 0, 0
	for _, a := range archives {
		if a.hold || a.age < 180 {
			remain++
		} else {
			expired++
		}
	}
	fmt.Printf("留存 %d 条（阈值 180 天）：过期清理 %d 条，legal_hold 保留 %d 条\n",
		len(archives), expired, remain)
	fmt.Println("E2EE：ciphertext 消息 1 条，明文扫描跳过 1 条，只保留元数据 hash 与举报入口")
}
