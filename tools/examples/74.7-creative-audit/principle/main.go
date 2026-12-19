// 74.7 创意、素材与广告审核 · 原理版：纯 Go 标准库。
// 演示：素材规则机审（尺寸 / 大小 / 时长 / 敏感词 / 落地页域名白名单 / 行业资质）、
// 素材 SHA-256 去重、创作版本状态机（pending → machine_pass → approved/rejected/superseded）、
// 已通过版本不可改、回滚到已通过版本、线上违规暂停与申诉恢复。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type qualification map[string]string // category -> cert no

type version struct {
	creative string
	version  int
	format   string // image / video
	w, h     int
	sizeKB   int
	durS     int
	copyText string
	domain   string
	category string
	sha      string
	state    string // pending / machine_pass / approved / rejected / superseded
	reason   string
}

var (
	sensitive = []string{"最好", "国家级", "根治", "第一"}
	allowlist = map[string]bool{"shop.example.com": true, "www.example.com": true}
	needCert  = map[string]string{"medical": "医疗广告审查证明", "financial": "金融许可证"}
	quals     = qualification{} // 广告主 adv1 初始没有医疗资质
	versions  []version
	active    = map[string]int{} // creative -> active version
	cState    = map[string]string{"C-1001": "offline", "C-1002": "offline"}
)

func faceHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:8]
}

func submit(c, format string, w, h, sizeKB, dur int, text, domain, cat, asset string) version {
	v := version{creative: c, format: format, w: w, h: h, sizeKB: sizeKB, durS: dur,
		copyText: text, domain: domain, category: cat, sha: faceHash(asset), state: "pending"}
	for _, old := range versions {
		if old.creative == c {
			v.version = old.version + 1
		}
	}
	if v.version == 0 {
		v.version = 1
	}
	// 去重：同一个素材指纹，只要不在 rejected 状态就不许再次提交
	for _, old := range versions {
		if old.sha == v.sha && old.state != "rejected" {
			v.state = "rejected"
			v.reason = fmt.Sprintf("素材重复：已被 %s v%d 使用", old.creative, old.version)
			versions = append(versions, v)
			return v
		}
	}
	versions = append(versions, v)
	return v
}

func machineAudit(c string, ver int) {
	for i := range versions {
		v := &versions[i]
		if v.creative != c || v.version != ver || v.state != "pending" {
			continue
		}
		var reasons []string
		if v.format == "image" {
			if v.w < 600 || v.h < 300 {
				reasons = append(reasons, fmt.Sprintf("图片尺寸 %dx%d 小于 600x300", v.w, v.h))
			}
			if v.sizeKB > 5120 {
				reasons = append(reasons, "图片超过 5MB")
			}
		} else if v.format == "video" {
			if v.durS < 5 || v.durS > 60 {
				reasons = append(reasons, fmt.Sprintf("视频时长 %ds 不在 5-60s", v.durS))
			}
		}
		for _, w := range sensitive {
			if strings.Contains(v.copyText, w) {
				reasons = append(reasons, "敏感词["+w+"]")
			}
		}
		if !allowlist[v.domain] {
			reasons = append(reasons, "落地页域名不在白名单:"+v.domain)
		}
		if cert, ok := needCert[v.category]; ok && quals[v.category] == "" {
			reasons = append(reasons, "缺少行业资质:"+cert)
		}
		if len(reasons) > 0 {
			v.state, v.reason = "rejected", strings.Join(reasons, ";")
		} else {
			v.state = "machine_pass"
		}
		fmt.Printf("   机审 %s v%d: %s %s\n", c, ver, v.state, v.reason)
	}
}

func manualAudit(c string, ver int, approve bool, reason string) {
	for i := range versions {
		v := &versions[i]
		if v.creative != c || v.version != ver {
			continue
		}
		if v.state != "machine_pass" {
			fmt.Printf("   人工审核 %s v%d 被拒: 状态为 %s，只有 machine_pass 可进入人工审核\n", c, ver, v.state)
			return
		}
		if !approve {
			v.state, v.reason = "rejected", reason
			fmt.Printf("   人工审核 %s v%d: rejected %s\n", c, ver, reason)
			return
		}
		// 旧的 active 版本变 superseded
		if old := active[c]; old != 0 {
			for j := range versions {
				if versions[j].creative == c && versions[j].version == old {
					versions[j].state = "superseded"
				}
			}
		}
		v.state, v.reason = "approved", ""
		active[c] = ver
		cState[c] = "running"
		fmt.Printf("   人工审核 %s v%d: approved → active=v%d\n", c, ver, ver)
		return
	}
}

func rollback(c string, to int) {
	for _, v := range versions {
		if v.creative == c && v.version == to {
			if v.state != "approved" && v.state != "superseded" {
				fmt.Printf("   回滚 %s → v%d 被拒: 该版本状态为 %s，只能回滚到已通过版本\n", c, to, v.state)
				return
			}
			old := active[c]
			for j := range versions {
				if versions[j].creative == c && versions[j].version == old {
					versions[j].state = "superseded"
				}
				if versions[j].creative == c && versions[j].version == to {
					versions[j].state = "approved"
				}
			}
			active[c] = to
			cState[c] = "running"
			fmt.Printf("   回滚 %s → v%d: 成功，active=v%d\n", c, to, to)
			return
		}
	}
}

func main() {
	fmt.Println("=== 74.7 创意审核：规则 + 状态机 ===")
	fmt.Println("规则: 图片>=600x300 且 <=5MB；视频 5-60s；敏感词[最好 国家级 根治 第一]；域名白名单[shop.example.com www.example.com]；医疗需医疗广告审查证明、金融需金融许可证")

	fmt.Println("\n1. C-1001 v1：图片 1200x628 2048KB 文案「换季清仓 限时 8 折」域名 shop.example.com")
	submit("C-1001", "image", 1200, 628, 2048, 0, "换季清仓 限时 8 折", "shop.example.com", "general", "phone-clearance-v1.png")
	machineAudit("C-1001", 1)
	manualAudit("C-1001", 1, true, "")

	fmt.Println("\n2. C-1001 v2：只改文案为「全网最好用的手机」")
	submit("C-1001", "image", 1200, 628, 2048, 0, "全网最好用的手机", "shop.example.com", "general", "phone-clearance-v2.png")
	machineAudit("C-1001", 2)
	manualAudit("C-1001", 2, true, "")
	fmt.Printf("   当前 active 仍是 C-1001 v%d\n", active["C-1001"])

	fmt.Println("\n3. C-1001 v3：图片 1080x1080 文案「周末上新 满 200 减 30」域名 www.example.com")
	submit("C-1001", "image", 1080, 1080, 1024, 0, "周末上新 满 200 减 30", "www.example.com", "general", "weekend-new-v3.png")
	machineAudit("C-1001", 3)
	manualAudit("C-1001", 3, true, "")
	fmt.Printf("   当前 active=C-1001 v%d，v1 变 superseded\n", active["C-1001"])

	fmt.Println("\n4. C-1002 v1 复用 C-1001 v1 的素材文件")
	submit("C-1002", "image", 1200, 628, 2048, 0, "换季清仓 限时 8 折", "shop.example.com", "general", "phone-clearance-v1.png")
	for _, v := range versions {
		if v.creative == "C-1002" {
			fmt.Printf("   提交结果: %s %s\n", v.state, v.reason)
		}
	}

	fmt.Println("\n5. C-1002 医疗行业：先无资质，补资质后再提交")
	v2 := submit("C-1002", "image", 750, 400, 800, 0, "正规医疗咨询", "shop.example.com", "medical", "med-v1.png")
	machineAudit("C-1002", v2.version)
	quals["medical"] = "MED-2026-001"
	v3 := submit("C-1002", "image", 750, 400, 800, 0, "正规医疗咨询", "shop.example.com", "medical", "med-v1.png")
	machineAudit("C-1002", v3.version)
	manualAudit("C-1002", v3.version, true, "")

	fmt.Println("\n6. 回滚 C-1001：到 v1 成功，到已驳回的 v2 被拒")
	rollback("C-1001", 1)
	rollback("C-1001", 2)
	fmt.Printf("   当前 C-1001 active=v%d\n", active["C-1001"])

	fmt.Println("\n7. 线上违规处置：暂停 C-1001，申诉通过后恢复")
	cState["C-1001"] = "paused"
	fmt.Println("   违规暂停: C-1001 state=paused")
	cState["C-1001"] = "running"
	fmt.Println("   申诉通过: C-1001 state=running")

	fmt.Println("\n=== 最终状态 ===")
	idx := map[string]int{}
	for _, v := range versions {
		idx[v.creative]++
		flag := ""
		if active[v.creative] == v.version && v.state == "approved" {
			flag = " ← active"
		}
		fmt.Printf("  %s v%d %-12s sha=%s reason=%s%s\n", v.creative, v.version, v.state, v.sha, v.reason, flag)
	}
	fmt.Printf("  C-1001 状态=%s active=v%d；C-1002 状态=%s active=v%d\n",
		cState["C-1001"], active["C-1001"], cState["C-1002"], active["C-1002"])
}
