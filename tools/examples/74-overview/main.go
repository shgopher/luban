// 74 章概论「五笔账」：把 74.1–74.5 的关键数字用 Go 标准库复算一遍。
//
// 边界说明：输入来自各节已经保存的实测 / 仿真回显（74.1 的四段漏斗与延迟预算、
// 74.2 的集合运算与 100 万台仿真、74.3 的 eCPM 折算与预算平滑、74.4 的六笔
// 转化归因与扣量、74.5 的频控与 holdout 增量）；本程序不重新连 Redis /
// PostgreSQL / nginx，只验证算术、确定性仿真与各节数字是否能对上。
//
// 跑法：go run .
package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func mustEqInt(label string, got, want int) {
	if got != want {
		panic(fmt.Sprintf("%s: got %d, want %d", label, got, want))
	}
}

// mustEqFloat 允许 0.005 的误差：正文按两位小数四舍五入写数字（如 26.7946 写成 26.79）。
func mustEqFloat(label string, got, want float64) {
	if math.Abs(got-want) > 0.005 {
		panic(fmt.Sprintf("%s: got %v, want %v", label, got, want))
	}
}

// comma 把整数写成千分位形式（120044 → "120,044"），只为和正文的写法对齐。
func comma(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		return "-" + out
	}
	return out
}

// lcg 是线性同余伪随机数（Linear Congruential Generator）：同一个种子每次
// 跑出同一串 0~1 的小数。74.2 / 74.4 / 74.5 的原理版都用它，这里照抄同一实现，
// 种子也照抄，才能复现出各节正文里的那一组数字。
func lcg(seed uint64) func() float64 {
	x := seed
	return func() float64 {
		x = x*6364136223846793005 + 1442695040888963407
		return float64(x>>11) / float64(1<<53)
	}
}

// §74.1 全景：10 万请求的漏斗、三种计费口径与端到端延迟预算。
func account1() {
	const req = 100000
	const fill, ctr, cvr = 0.60, 0.020, 0.050
	imp := int(float64(req) * fill)
	clk := int(float64(imp) * ctr)
	conv := int(float64(clk) * cvr)
	mustEqInt("74.1 曝光", imp, 60000)
	mustEqInt("74.1 点击", clk, 1200)
	mustEqInt("74.1 转化", conv, 60)

	const cpm, cpc, cpa = 12.0, 0.60, 30.0
	revCPM := float64(imp) / 1000 * cpm
	revCPC := float64(clk) * cpc
	revCPA := float64(conv) * cpa
	mustEqFloat("74.1 CPM 收入", revCPM, 720)
	mustEqFloat("74.1 CPC 收入", revCPC, 720)
	mustEqFloat("74.1 CPA 收入", revCPA, 1800)
	mustEqFloat("74.1 CPA eCPM", revCPA/float64(imp)*1000, 30)

	convHalf := int(float64(clk) * cvr * 0.5)
	revCPA2 := float64(convHalf) * cpa
	mustEqFloat("74.1 CVR 减半 CPA 收入", revCPA2, 900)

	total := 0.0
	for _, ms := range []float64{20, 10, 35, 2, 20} {
		total += ms
	}
	mustEqFloat("74.1 延迟合计", total, 87)

	fmt.Printf("[1] 全景 10 万请求 → 6 万曝光（60%%）→ %s 点击（2.0%%）→ %d 转化（5.0%%）；CPM 12→%.0f 元、CPC 0.60→%.0f 元、CPA 30→%.0f 元（eCPM %.2f）；CVR 减半 CPA %.0f 元、CPM 仍 %.0f 元；P99 预算 %.1f ms，余量 %.1f ms\n",
		comma(clk), conv, revCPM, revCPC, revCPA, revCPA/float64(imp)*1000, revCPA2, revCPM, total, 100-total)
}

// §74.2 定向与人群：8 台设备手算 + 100 万台集合仿真 + 匹配率折算。
func account2() {
	var a, b, e [9]bool
	for _, id := range []int{1, 2, 3, 4, 5} {
		a[id] = true
	}
	for _, id := range []int{4, 5, 6, 7} {
		b[id] = true
	}
	for _, id := range []int{5, 7} {
		e[id] = true
	}
	inter, union, deliver := 0, 0, 0
	for i := 1; i <= 8; i++ {
		if a[i] && b[i] {
			inter++
		}
		if a[i] || b[i] {
			union++
		}
		if (a[i] || b[i]) && !e[i] {
			deliver++
		}
	}
	mustEqInt("74.2 交集", inter, 2)
	mustEqInt("74.2 并集", union, 7)
	mustEqInt("74.2 可投放", deliver, 5)
	reach := int(float64(deliver) * 0.60)
	mustEqInt("74.2 匹配 60% 可触达", reach, 3)

	const universe = 1_000_000
	r := lcg(20261122)
	tag := make([]bool, universe)
	upload := make([]bool, universe)
	for i := 0; i < universe; i++ {
		if r() < 0.12 {
			tag[i] = true
		}
		if r() < 0.08 {
			upload[i] = true
		}
	}
	exclude := make([]bool, universe)
	for i := 0; i < universe; i++ {
		if upload[i] && r() < 0.25 {
			exclude[i] = true
		}
	}
	tagN, uploadN, exN, interN, unionN, deliverN := 0, 0, 0, 0, 0, 0
	for i := 0; i < universe; i++ {
		if tag[i] {
			tagN++
		}
		if upload[i] {
			uploadN++
		}
		if exclude[i] {
			exN++
		}
		if tag[i] && upload[i] {
			interN++
		}
		if tag[i] || upload[i] {
			unionN++
		}
		if (tag[i] || upload[i]) && !exclude[i] {
			deliverN++
		}
	}
	mustEqInt("74.2 标签包", tagN, 120044)
	mustEqInt("74.2 上传包", uploadN, 80061)
	mustEqInt("74.2 仿真交集", interN, 9622)
	mustEqInt("74.2 仿真并集", unionN, 190483)
	mustEqInt("74.2 排除包", exN, 20099)
	mustEqInt("74.2 可投放人群", deliverN, 170384)
	if deliverN != unionN-exN {
		panic("74.2 可投放 != 并集 − 排除")
	}
	pay55 := int(float64(deliverN) * 0.55)
	pay70 := int(float64(deliverN) * 0.70)
	pay15 := int(float64(deliverN) * 0.15)
	mustEqInt("74.2 手机号哈希 55%", pay55, 93711)
	mustEqInt("74.2 OAID 70%", pay70, 119268)
	mustEqInt("74.2 IDFA 15%", pay15, 25557)

	fmt.Printf("[2] 定向 8 台设备：并集 %d、交集 %d、减排除 {5,7} 剩 %d，匹配 60%% 可触达 %d；100 万台仿真：标签 %s / 上传 %s / 交集 %s / 并集 %s / 排除 %s / 可投放 %s；匹配 55%%→%s、70%%→%s、15%%→%s\n",
		union, inter, deliver, reach,
		comma(tagN), comma(uploadN), comma(interN), comma(unionN), comma(exN), comma(deliverN),
		comma(pay55), comma(pay70), comma(pay15))
}

type ad struct {
	name, mode      string
	bid, pctr, pcvr float64
}

// eCPM 把四种计费方式的出价折算成同一个千次曝光价；与 74.3 的 eCPM() 同口径。
func (a ad) eCPM() float64 {
	switch a.mode {
	case "CPM":
		return a.bid
	case "CPC":
		return a.bid * a.pctr * 1000
	default: // CPA / oCPX
		return a.bid * a.pctr * a.pcvr * 1000
	}
}

// §74.3 竞价与计费：eCPM 排序、一价 vs 二价、预算平滑、无效点击过滤。
func account3() {
	ads := []ad{
		{"A 品牌 CPM", "CPM", 18, 0.018, 0},
		{"B 效果 CPC", "CPC", 1.20, 0.025, 0},
		{"C 转化 CPA", "CPA", 28, 0.030, 0.035},
		{"D oCPX", "oCPX", 45, 0.028, 0.040},
	}
	sort.Slice(ads, func(i, j int) bool { return ads[i].eCPM() > ads[j].eCPM() })
	mustEqFloat("74.3 D eCPM", ads[0].eCPM(), 50.40)
	mustEqFloat("74.3 B eCPM", ads[1].eCPM(), 30.00)
	mustEqFloat("74.3 C eCPM", ads[2].eCPM(), 29.40)
	mustEqFloat("74.3 A eCPM", ads[3].eCPM(), 18.00)
	win, second := ads[0], ads[1]
	firstPrice := win.eCPM() / 1000 / win.pctr / win.pcvr
	secondPrice := (second.eCPM() + 0.01) / 1000 / win.pctr / win.pcvr
	mustEqFloat("74.3 一价", firstPrice, 45.00)
	mustEqFloat("74.3 二价", secondPrice, 26.79)

	// 预算平滑：日预算 10000 元、CPM 10 元、全天总供给 200 万次曝光（与 74.3/pacing 同参数）。
	weights := []float64{0.2, 0.2, 0.6, 1.0, 1.4, 1.6, 1.5, 1.4, 1.3, 1.2, 1.2, 1.3,
		1.4, 1.3, 1.2, 1.2, 1.3, 1.5, 1.8, 2.0, 2.2, 2.0, 1.5, 1.0}
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	dayCost := 2_000_000.0 / 1000 * 10.0
	exhaustOf := func(mode string) int {
		left, exhaust := 10000.0, 24
		for h, w := range weights {
			supplyCost := w / sum * dayCost
			allow := left
			if mode == "按流量比例" {
				allow = 10000.0 * w / sum
			}
			spend := math.Min(supplyCost, math.Min(allow, left))
			left -= spend
			if left <= 0.01 && exhaust == 24 {
				exhaust = h + 1
			}
		}
		return exhaust
	}
	mustEqInt("74.3 尽快耗尽小时", exhaustOf("尽快"), 15)
	mustEqInt("74.3 按流量比例耗尽小时", exhaustOf("按流量比例"), 24)

	// 无效点击过滤：6000 次点击、CPC 0.60 元（与 74.3/clicks 同参数）。
	const clicks, cpc = 6000, 0.60
	rev := make([]float64, 3)
	for i, invalid := range []float64{0.05, 0.10, 0.20} {
		valid := int(float64(clicks) * (1 - invalid))
		rev[i] = float64(valid) * cpc
	}
	mustEqFloat("74.3 无效 5%", rev[0], 3420)
	mustEqFloat("74.3 无效 10%", rev[1], 3240)
	mustEqFloat("74.3 无效 20%", rev[2], 2880)
	mustEqFloat("74.3 未过滤", float64(clicks)*cpc, 3600)

	fmt.Printf("[3] 竞价 eCPM A %.2f / B %.2f / C %.2f / D %.2f → %s 胜；一价 %.2f、二价 %.2f 元/次转化；预算平滑 尽快第 %d 小时耗尽 vs 按流量比例第 %d 小时；无效点击 5%%/10%%/20%% → %.0f / %.0f / %.0f 元（未过滤 %.0f）\n",
		ads[3].eCPM(), ads[1].eCPM(), ads[2].eCPM(), ads[0].eCPM(), win.name,
		firstPrice, secondPrice, exhaustOf("尽快"), exhaustOf("按流量比例"),
		rev[0], rev[1], rev[2], float64(clicks)*cpc)
}

type touch struct {
	ch string
	t  float64 // 距首次触达的小时数
}

type user struct {
	id     string
	touch  []touch
	convAt float64 // 转化时间（小时）
}

var channels = []string{"信息流", "搜索", "联盟", "私域"}

// credit 按归因模型把一次转化拆给各渠道（与 74.4 同口径：7 天窗口）。
func credit(u user, model string) map[string]float64 {
	c := map[string]float64{}
	var valid []touch
	for _, t := range u.touch {
		if u.convAt-t.t <= 168 {
			valid = append(valid, t)
		}
	}
	if len(valid) == 0 {
		return c
	}
	switch model {
	case "last-click":
		c[valid[len(valid)-1].ch] = 1
	case "first-click":
		c[valid[0].ch] = 1
	case "linear":
		for _, t := range valid {
			c[t.ch] += 1 / float64(len(valid))
		}
	case "time-decay":
		sum := 0.0
		w := make([]float64, len(valid))
		for i, t := range valid {
			w[i] = math.Pow(0.5, (u.convAt-t.t)/48)
			sum += w[i]
		}
		for i, t := range valid {
			c[t.ch] += w[i] / sum
		}
	case "position-based":
		if len(valid) == 1 {
			c[valid[0].ch] = 1
		} else if len(valid) == 2 {
			c[valid[0].ch] += 0.5
			c[valid[1].ch] += 0.5
		} else {
			c[valid[0].ch] += 0.4
			c[valid[len(valid)-1].ch] += 0.4
			share := 0.2 / float64(len(valid)-2)
			for _, t := range valid[1 : len(valid)-1] {
				c[t.ch] += share
			}
		}
	}
	return c
}

// §74.4 归因与反作弊：六笔转化、五种模型、归因窗口、扣量。
func account4() {
	users := []user{
		{"u1", []touch{{"信息流", 0}, {"搜索", 48}, {"联盟", 120}}, 144},
		{"u2", []touch{{"联盟", 24}, {"信息流", 96}}, 98},
		{"u3", []touch{{"搜索", 0}, {"搜索", 72}, {"私域", 144}}, 192},
		{"u4", []touch{{"信息流", 0}, {"联盟", 12}, {"搜索", 20}, {"私域", 30}}, 31},
		{"u5", []touch{{"私域", 0}}, 2},
		{"u6", []touch{{"信息流", 100}, {"搜索", 160}, {"联盟", 200}}, 220},
	}
	const value = 200.0
	spend := map[string]float64{"信息流": 300, "搜索": 250, "联盟": 150, "私域": 120}
	models := []string{"last-click", "first-click", "linear", "time-decay", "position-based"}
	rev := map[string]map[string]float64{}
	for _, m := range models {
		row := map[string]float64{}
		for _, u := range users {
			for ch, share := range credit(u, m) {
				row[ch] += share * value
			}
		}
		rev[m] = row
	}
	mustEqFloat("74.4 last-click 信息流", rev["last-click"]["信息流"], 200.0)
	mustEqFloat("74.4 last-click 搜索", rev["last-click"]["搜索"], 0.0)
	mustEqFloat("74.4 last-click 联盟", rev["last-click"]["联盟"], 400.0)
	mustEqFloat("74.4 last-click 私域", rev["last-click"]["私域"], 600.0)
	mustEqFloat("74.4 last-click 信息流 ROAS", rev["last-click"]["信息流"]/spend["信息流"], 0.67)
	mustEqFloat("74.4 last-click 联盟 ROAS", rev["last-click"]["联盟"]/spend["联盟"], 2.67)
	mustEqFloat("74.4 last-click 私域 ROAS", rev["last-click"]["私域"]/spend["私域"], 5.00)
	mustEqFloat("74.4 first-click 信息流 ROAS", rev["first-click"]["信息流"]/spend["信息流"], 2.00)
	mustEqFloat("74.4 first-click 搜索 ROAS", rev["first-click"]["搜索"]/spend["搜索"], 0.80)
	mustEqFloat("74.4 linear 搜索 ROAS", rev["linear"]["搜索"]/spend["搜索"], 1.13)

	winCount := map[float64]int{}
	for _, win := range []float64{1, 24, 72} {
		cnt := 0
		for _, u := range users {
			hit := false
			for _, t := range u.touch {
				if u.convAt-t.t <= win {
					hit = true
				}
			}
			if hit {
				cnt++
			}
		}
		winCount[win] = cnt
	}
	mustEqInt("74.4 窗口 1h", winCount[1], 1)
	mustEqInt("74.4 窗口 24h", winCount[24], 5)
	mustEqInt("74.4 窗口 72h", winCount[72], 6)

	type click struct {
		dev     int
		ctitSec float64
		install bool
	}
	r := lcg(7404)
	var clicks []click
	for d := 0; d < 200; d++ {
		n := 1 + int(r()*2)
		for i := 0; i < n; i++ {
			install := r() < 0.10
			ctit := 60 + r()*3600
			if install {
				ctit = 3 + r()*600
			}
			clicks = append(clicks, click{d, ctit, install})
		}
	}
	for i := 0; i < 60; i++ {
		clicks = append(clicks, click{999, 0.5 + r()*0.4, true})
	}
	perDev := map[int][]click{}
	for _, c := range clicks {
		perDev[c.dev] = append(perDev[c.dev], c)
	}
	suspicious, deduct, fastInstalls := 0, 0.0, 0
	for dev, cs := range perDev {
		fast := 0
		for _, c := range cs {
			if c.install && c.ctitSec < 3 {
				fast++
			}
		}
		if len(cs) > 20 || (fast > 10 && fast*2 > len(cs)) {
			suspicious++
			deduct += float64(len(cs)) * 0.60
			if dev == 999 {
				fastInstalls = fast
			}
		}
	}
	mustEqInt("74.4 总点击", len(clicks), 344)
	mustEqInt("74.4 设备数", len(perDev), 201)
	mustEqInt("74.4 作弊设备", suspicious, 1)
	mustEqInt("74.4 999 号快速安装", fastInstalls, 60)
	mustEqFloat("74.4 扣回", deduct, 36)

	fmt.Printf("[4] 归因 6 笔 × 200 元：last-click 信息流 %.0f / 搜索 %.0f / 联盟 %.0f / 私域 %.0f（ROAS %.2f / %.2f / %.2f / %.2f）；first-click 信息流 %.2f、搜索 %.2f；linear 搜索 %.2f；窗口 1h %d/6（17%%）、24h %d/6（83%%）、72h %d/6（100%%）；作弊 999 号 %d 次点击全部 3 秒内安装，扣回 %.0f 元\n",
		rev["last-click"]["信息流"], rev["last-click"]["搜索"], rev["last-click"]["联盟"], rev["last-click"]["私域"],
		rev["last-click"]["信息流"]/spend["信息流"], rev["last-click"]["搜索"]/spend["搜索"],
		rev["last-click"]["联盟"]/spend["联盟"], rev["last-click"]["私域"]/spend["私域"],
		rev["first-click"]["信息流"]/spend["信息流"], rev["first-click"]["搜索"]/spend["搜索"],
		rev["linear"]["搜索"]/spend["搜索"],
		winCount[1], winCount[24], winCount[72], fastInstalls, deduct)
}

type capResult struct {
	name                string
	imp, reach          int
	clicks, conv        int
	spend               float64
	cpa                 float64
	incConv, incPer100k float64
	ciLow               float64
}

// runCap：100 万用户、7 天、预算 2 万元、CPM 10 元，模拟「每用户最多看 capK 次」；
// capK=0 表示不限；每 10 个用户抽 1 个进 holdout 对照组。与 74.5 同参数同种子。
func runCap(capK int, ctr []float64) capResult {
	const users, days = 1_000_000, 7
	const cpm, budget, targetProb, baseConv, adCVR = 10.0, 20000.0, 0.30, 0.005, 0.08

	r := lcg(7405)
	expo := make([]int, users)
	ctrl := make([]bool, users)
	for u := 0; u < users; u++ {
		ctrl[u] = u%10 == 0
	}
	var imp, reach, clicks, conv int
	spend := 0.0
	for d := 0; d < days; d++ {
		for u := 0; u < users; u++ {
			if ctrl[u] || r() >= targetProb {
				continue
			}
			limit := capK
			if capK == 0 {
				limit = days
			}
			if expo[u] >= limit || spend+cpm/1000.0 > budget+1e-9 {
				continue
			}
			expo[u]++
			imp++
			if expo[u] == 1 {
				reach++
			}
			spend += cpm / 1000.0
			j := expo[u] - 1
			if j >= len(ctr) {
				j = len(ctr) - 1
			}
			if r() < ctr[j] {
				clicks++
				if r() < adCVR {
					conv++
				}
			}
		}
	}

	r2 := lcg(99)
	ctrlN, ctrlConv, treatN, treatConv := 0, 0, 0, 0
	for u := 0; u < users; u++ {
		organic := 0
		if r2() < baseConv {
			organic = 1
		}
		if ctrl[u] {
			ctrlN++
			ctrlConv += organic
		} else {
			treatN++
			treatConv += organic
		}
	}
	treatConv += conv
	pT, pC := float64(treatConv)/float64(treatN), float64(ctrlConv)/float64(ctrlN)
	inc := pT - pC
	se := math.Sqrt(pT*(1-pT)/float64(treatN) + pC*(1-pC)/float64(ctrlN))
	name := strconv.Itoa(capK)
	if capK == 0 {
		name = "不限"
	}
	return capResult{name, imp, reach, clicks, conv, spend, spend / float64(conv),
		inc, inc * 100000, (inc - 1.96*se) * 100000}
}

// §74.5 预算频控与效果衡量：频控边际 CPA、holdout 增量、预算平滑。
func account5() {
	ctr := []float64{0.030, 0.015, 0.008, 0.004, 0.002, 0.001, 0.0005}
	var res []capResult
	for _, capK := range []int{1, 2, 3, 0} {
		res = append(res, runCap(capK, ctr))
	}
	mustEqInt("74.5 上限 1 曝光", res[0].imp, 825839)
	mustEqInt("74.5 上限 2 曝光", res[1].imp, 1428389)
	mustEqInt("74.5 上限 3 曝光", res[2].imp, 1745910)
	mustEqInt("74.5 不限曝光", res[3].imp, 1887454)
	mustEqFloat("74.5 上限 1 CPA", res[0].cpa, 4.04)
	mustEqFloat("74.5 上限 2 CPA", res[1].cpa, 5.35)
	mustEqFloat("74.5 上限 3 CPA", res[2].cpa, 6.04)
	mustEqFloat("74.5 不限 CPA", res[3].cpa, 6.41)
	marg := make([]float64, 3)
	for i := 1; i < len(res); i++ {
		a, b := res[i-1], res[i]
		marg[i-1] = (b.spend - a.spend) / float64(b.conv-a.conv)
	}
	mustEqFloat("74.5 边际 CPA 1→2", marg[0], 9.58)
	mustEqFloat("74.5 边际 CPA 2→3", marg[1], 14.43)
	mustEqFloat("74.5 边际 CPA 3→不限", marg[2], 27.75)
	mustEqFloat("74.5 holdout 上限 1", res[0].incConv*100, 0.199)
	mustEqFloat("74.5 holdout 上限 2", res[1].incConv*100, 0.269)
	mustEqFloat("74.5 holdout 上限 3", res[2].incConv*100, 0.293)
	mustEqFloat("74.5 holdout 不限", res[3].incConv*100, 0.299)

	// 预算平滑：2 万元预算、CPM 10 元、全天总供给 300 万次曝光（与 74.5 同参数）。
	weights := []float64{0.2, 0.2, 0.6, 1.0, 1.4, 1.6, 1.5, 1.4, 1.3, 1.2, 1.2, 1.3,
		1.4, 1.3, 1.2, 1.2, 1.3, 1.5, 1.8, 2.0, 2.2, 2.0, 1.5, 1.0}
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	exhaustOf := func(mode string) int {
		remaining, exhaust := 20000.0, 24
		for h, w := range weights {
			supplyCost := w / sum * 3_000_000 / 1000 * 10.0
			allow := remaining
			if mode == "按流量比例" {
				allow = 20000.0 * (w / sum)
			}
			spend := math.Min(supplyCost, math.Min(allow, remaining))
			remaining -= spend
			if remaining <= 0.01 && exhaust == 24 {
				exhaust = h + 1
			}
		}
		return exhaust
	}
	mustEqInt("74.5 尽快耗尽小时", exhaustOf("尽快"), 19)
	mustEqInt("74.5 按流量比例耗尽小时", exhaustOf("按流量比例"), 24)

	fmt.Printf("[5] 频控 1/2/3/不限：曝光 %s / %s / %s / %s，CPA %.2f / %.2f / %.2f / %.2f；边际 CPA %.2f / %.2f / %.2f；holdout +%.3f / +%.3f / +%.3f / +%.3f pp；预算平滑 尽快第 %d 小时花完 vs 按流量比例第 %d 小时\n",
		comma(res[0].imp), comma(res[1].imp), comma(res[2].imp), comma(res[3].imp),
		res[0].cpa, res[1].cpa, res[2].cpa, res[3].cpa,
		marg[0], marg[1], marg[2],
		res[0].incConv*100, res[1].incConv*100, res[2].incConv*100, res[3].incConv*100,
		exhaustOf("尽快"), exhaustOf("按流量比例"))
}

func main() {
	account1()
	account2()
	account3()
	account4()
	account5()
}
