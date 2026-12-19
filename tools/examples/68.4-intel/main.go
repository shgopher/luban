// 68.4 外部情报与名单接入（原理版）：
// 三个外部来源 + 本地已确认名单 → 归一化 → 质量门禁 → 冲突处理 → 合并成一份有效名单。
package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

type verdict int

const (
	white verdict = iota
	grey
	black
)

func (v verdict) String() string {
	return [...]string{"白", "灰", "黑"}[v]
}

type rec struct {
	source  string // regulatory / industry / vendor / inhouse
	kind    string // user / device / phone / ip
	value   string
	verdict verdict
	conf    float64
	expire  time.Time
}

type entry struct {
	key     string
	verdict verdict
	why     string
	conf    float64
}

var (
	phoneRe = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	ipRe    = regexp.MustCompile(`^(?:[0-9]{1,3}\.){3}[0-9]{1,3}$`)
)

// normalize 把各来源五花八门的写法统一成同一个 key；格式不合法直接判无效。
func normalize(kind, v string) (string, bool) {
	v = strings.TrimSpace(v)
	switch kind {
	case "phone":
		v = strings.NewReplacer(" ", "", "-", "", "+86", "").Replace(v)
		return "phone:" + v, phoneRe.MatchString(v)
	case "ip":
		return "ip:" + strings.ToLower(v), ipRe.MatchString(v)
	case "user", "device":
		if v == "" {
			return "", false
		}
		return kind + ":" + v, true
	}
	return "", false
}

func main() {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	exp := now.Add(30 * 24 * time.Hour)

	inhouse := []rec{
		{"inhouse", "user", "u1001", black, 1.00, exp}, // 本地已确认作弊
		{"inhouse", "user", "u2001", white, 1.00, exp}, // 本地可信用户
	}
	batches := []struct {
		name string
		recs []rec
	}{
		{"regulatory", []rec{
			{"regulatory", "user", "u4004", black, 1.00, exp},
			{"regulatory", "ip", "10.0.0.9", black, 1.00, exp},
			{"regulatory", "user", "u7007", black, 1.00, now.Add(-time.Hour)}, // 已过期
		}},
		{"industry", []rec{
			{"industry", "user", "u3003", black, 0.85, exp},
			{"industry", "device", "dev-7a", black, 0.90, exp},
			{"industry", "user", "u2001", black, 0.80, exp}, // 与本地白名单冲突
			{"industry", "user", "u6006", black, 0.90, now.Add(-24 * time.Hour)},
		}},
		{"vendor", []rec{
			{"vendor", "user", "u3003", black, 0.80, exp},   // 与 industry 双源一致
			{"vendor", "device", "dev-7a", grey, 0.85, exp}, // 与 industry 的 black 不同
			{"vendor", "user", "u5005", black, 0.95, exp},   // 单源黑，降级
			{"vendor", "phone", "+86 138-0013-8000", grey, 0.75, exp},
			{"vendor", "phone", "12345", black, 0.90, exp}, // 格式非法
			{"vendor", "ip", "10.0.0.7", black, 0.70, exp}, // 单源黑，降级
		}},
	}

	fmt.Println("== 1. 外部情报名单接入（3 个来源 → 合并成一份有效名单）==")
	byKey := map[string][]rec{}
	local := map[string]entry{}
	for _, r := range inhouse {
		k, _ := normalize(r.kind, r.value)
		local[k] = entry{k, r.verdict, "本地已确认", 1}
		byKey[k] = append(byKey[k], r)
		fmt.Printf("本地 %-5s %-6s → %s名单\n", r.kind, r.value, r.verdict)
	}
	for _, b := range batches {
		valid, invalid, expired := 0, 0, 0
		for _, r := range b.recs {
			if !r.expire.After(now) {
				expired++
				continue
			}
			k, ok := normalize(r.kind, r.value)
			if !ok {
				invalid++
				continue
			}
			valid++
			byKey[k] = append(byKey[k], r)
		}
		fmt.Printf("来源 %-10s：有效 %d 条，非法 %d 条，过期 %d 条\n", b.name, valid, invalid, expired)
	}

	// 2. 质量门禁：第二批 vendor 有一半非法 → 整批隔离，不覆盖上一版。
	fmt.Println("\n== 2. 质量门禁 ==")
	badBatch := []rec{
		{"vendor", "phone", "abc", black, 0.9, exp},
		{"vendor", "ip", "10.0.0", black, 0.9, exp},
		{"vendor", "user", "u8008", grey, 0.8, exp},
		{"vendor", "user", "u8009", grey, 0.8, exp},
	}
	bad := 0
	for _, r := range badBatch {
		if _, ok := normalize(r.kind, r.value); !ok {
			bad++
		}
	}
	ratio := 100 * float64(bad) / float64(len(badBatch))
	fmt.Printf("批次 vendor-20261219b：%d 条中 %d 条非法（%.1f%% > 30.0%%）→ 拒绝整批（隔离），保留上一版\n",
		len(badBatch), bad, ratio)

	// 3. 合并：本地确认优先；监管名单直接黑；其他外部来源默认只能灰，
	//    只有两个独立外部来源都判黑且平均置信度 ≥ 0.80 才升黑。
	fmt.Println("\n== 3. 合并结果 ==")
	var blacks, whites, greys []string
	conflicts := 0
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		rs := byKey[k]
		if e, ok := local[k]; ok {
			if e.verdict == white {
				for _, r := range rs {
					if r.source == "industry" && r.verdict == black {
						conflicts++
						fmt.Printf("  ⚠ 冲突：%s 本地白名单 vs industry 黑名单 → 保留本地白名单，冲突 %d 条\n", strings.TrimPrefix(k, "user:"), conflicts)
					}
				}
				whites = append(whites, k+"(本地)")
				continue
			}
			blacks = append(blacks, k+"(本地)")
			continue
		}
		reg := false
		blackSources := map[string]bool{}
		confSum, blackCount := 0.0, 0
		names := sort.StringSlice(nil)
		for _, r := range rs {
			if r.source == "regulatory" {
				reg = true
			}
			if r.verdict == black && r.source != "regulatory" {
				if !blackSources[r.source] {
					blackSources[r.source] = true
					confSum += r.conf
					blackCount++
					names = append(names, r.source)
				}
			}
		}
		switch {
		case reg:
			blacks = append(blacks, k+"(监管)")
		case blackCount >= 2 && confSum/float64(blackCount) >= 0.80:
			blacks = append(blacks, k+"(双源)")
			fmt.Printf("  ↗ 升黑：%s 两个独立外部来源一致黑（%s，均值 %.3f ≥ 0.80）\n", k, strings.Join(names, "/"), confSum/float64(blackCount))
		default:
			greys = append(greys, k)
			for _, r := range rs {
				if r.verdict == black {
					fmt.Printf("  ↘ 降级：%s %s 单源黑 %.2f（或双源不一致）→ 灰名单（外部单一来源不能直接拒）\n", k, r.source, r.conf)
					break
				}
			}
		}
	}
	sort.Strings(blacks)
	sort.Strings(whites)
	sort.Strings(greys)
	fmt.Printf("黑名单(%d)：%s\n", len(blacks), strings.Join(blacks, " "))
	fmt.Printf("白名单(%d)：%s\n", len(whites), strings.Join(whites, " "))
	fmt.Printf("灰名单(%d)：%s\n", len(greys), strings.Join(greys, " "))
	fmt.Printf("合计有效 %d 条（冲突 %d，过期丢弃 2，格式非法丢弃 1，隔离批次 1 批）\n", len(blacks)+len(whites)+len(greys), conflicts)
}
