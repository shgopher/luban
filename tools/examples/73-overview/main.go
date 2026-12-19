// 73 章概论「八笔账」：把 73.1–73.8 的关键数字用 Go 标准库复算一遍。
//
// 边界说明：输入来自各节已经保存的实测回显（浏览器、nginx、GraphQL 服务、
// 静态检查的原始值）；本程序不重新跑浏览器或服务，只验证算术、确定性算法
// （分页漂移、IEEE-754 精度、灰度分桶、N+1 计数）与各节数字是否能对上。
//
// 跑法：go run .
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func mustEqInt(label string, got, want int) {
	if got != want {
		panic(fmt.Sprintf("%s: got %d, want %d", label, got, want))
	}
}

func mustEqStr(label, got, want string) {
	if got != want {
		panic(fmt.Sprintf("%s: got %q, want %q", label, got, want))
	}
}

func mustEqFloat(label string, got, want float64) {
	if math.Abs(got-want) > 1e-9 {
		panic(fmt.Sprintf("%s: got %v, want %v", label, got, want))
	}
}

func joinInts(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// afterInsert 在列表头部插入 k 条新记录（id 比原最大值大），
// 返回插入后的完整列表；这就是 73.4 的插入场景。
func afterInsert(orig []int, k int) []int {
	inserted := make([]int, k)
	for i := 0; i < k; i++ {
		inserted[i] = orig[0] + k - i // 21,22,23 这类新 id，按倒序排在头部
	}
	return append(inserted, orig...)
}

// removeIDs 删除指定 id，保持剩余元素原有顺序。
func removeIDs(orig []int, drop map[int]bool) []int {
	out := make([]int, 0, len(orig))
	for _, id := range orig {
		if !drop[id] {
			out = append(out, id)
		}
	}
	return out
}

func pageOffset(list []int, offset, limit int) []int {
	if offset >= len(list) {
		return nil
	}
	end := offset + limit
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end]
}

func pageCursor(list []int, anchor, limit int) []int {
	out := make([]int, 0, limit)
	for _, id := range list {
		if id < anchor {
			out = append(out, id)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func missingFrom(expected, got []int) []int {
	seen := make(map[int]bool, len(got))
	for _, id := range got {
		seen[id] = true
	}
	out := make([]int, 0)
	for _, id := range expected {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func duplicateWith(page, first []int) []int {
	seen := make(map[int]bool, len(first))
	for _, id := range first {
		seen[id] = true
	}
	out := make([]int, 0)
	for _, id := range page {
		if seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// bucketOf 与 73.5 的 tests/bucket.js 同口径：
// sha256(uid) 十六进制前 8 位，转成整数后对 100 取余。
func bucketOf(uid string) int {
	sum := sha256.Sum256([]byte(uid))
	h := hex.EncodeToString(sum[:])[:8]
	v, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		panic(err)
	}
	return int(v % 100)
}

func ceilDiv(a, b int) int {
	return (a + b - 1) / b
}

func main() {
	accountRender()
	accountDevice()
	accountPlatform()
	accountContract()
	accountVersion()
	accountPipeline()
	accountGraphQL()
	accountAI()
}

func accountRender() {
	// 73.1：4G + CPU 4x，5 次中位数。
	csrReady, ssrReady := 1291, 250
	csrInteractive, ssrHydrated := 1294, 1199

	readyGain := float64(csrReady) / float64(ssrReady)                                     // 5.16 倍
	interactiveLead := float64(csrInteractive-ssrHydrated) / float64(csrInteractive) * 100 // 7.3%
	hydrationWindow := ssrHydrated - ssrReady                                              // 949 ms

	// 73.1 微前端：两个子应用各打一份公共库 vs 共享一份。
	withDup, shared := 310894, 155920
	dupBytes := withDup - shared // 154,974 B
	dupPct := float64(dupBytes) / float64(withDup) * 100
	estMs := float64(dupBytes) * 8 / 1.6e6 * 1000 // 字节→比特 ÷ 1.6 Mbps
	measuredGain := 1818 - 1103                   // 实测首屏就绪差 715 ms

	mustEqInt("csrReady-ssrReady", csrReady-ssrReady, 1041)
	mustEqInt("dupBytes", dupBytes, 154974)
	mustEqInt("measuredGain", measuredGain, 715)
	mustEqFloat("dupPct", dupPct, 49.8478581124113)
	mustEqFloat("readyGain", readyGain, 5.164)

	fmt.Printf("[1] 渲染边界 内容 %d→%d ms（%.2f 倍，正文 5.2 倍）；可交互 %d→%d ms（领先 %.1f%%，正文 7%%）；水合窗口 %d ms；重复 JS %s B（%.1f%%），传输下界 %.0f ms（实测差 %d ms）\n",
		csrReady, ssrReady, readyGain,
		csrInteractive, ssrHydrated, interactiveLead,
		hydrationWindow,
		comma(dupBytes), dupPct, estMs, measuredGain)
}

func accountDevice() {
	serial6, par6 := 2775, 1501
	serial12, par12 := 4599, 1441
	ratio6 := float64(serial6) / float64(par6)
	ratio12 := float64(serial12) / float64(par12)

	// 73.2 版本窗口：每 4 周发一版，按 N-2 支持（当前 + 2 个旧版 + 最多 1 个周期的升级拖尾）。
	releaseWeeks, oldVersions := 4, 2
	minWeeks := releaseWeeks * oldVersions
	maxWeeks := releaseWeeks * (oldVersions + 1)

	mustEqFloat("ratio6", ratio6, 1.8487674883411058)
	mustEqFloat("ratio12", ratio12, 3.191533657182512)
	mustEqInt("minWeeks", minWeeks, 8)
	mustEqInt("maxWeeks", maxWeeks, 12)

	fmt.Printf("[2] 设备边界 6 请求 串行 %d / 并发 %d ms = %.2f 倍；12 请求 %d / %d ms = %.2f 倍；每 %d 周发一版按 N-%d 支持约 %d–%d 周\n",
		serial6, par6, ratio6, serial12, par12, ratio12,
		releaseWeeks, oldVersions, minWeeks, maxWeeks)
}

func accountPlatform() {
	// 73.3 字节账：S=15,468 B；两端薄壳 1,062 + 1,076 B；P=2。
	logic, iosShell, androidShell := 15468, 1062, 1076
	repo1 := logic + iosShell + androidShell
	repo2 := 2*logic + iosShell + androidShell
	diff := repo2 - repo1
	reuse := float64(logic) / float64(repo1) * 100

	gzip1, gzip2 := 5589, 9884
	artifact1 := 4767 + 4764
	artifact2 := 4767 + 4764

	mustEqInt("repo1", repo1, 17606)
	mustEqInt("repo2", repo2, 33074)
	mustEqInt("sourceDiff", diff, 15468)
	mustEqInt("gzipDiff", gzip2-gzip1, 4295)
	mustEqInt("artifactDiff", artifact2-artifact1, 0)
	mustEqFloat("reuse", reuse, 87.85641258661819)

	fmt.Printf("[3] 平台边界 源码 %s vs %s B（差 %s）；gzip %s vs %s（差 %s）；产物 %s+%s=%s 两边差 %d；源码复用率 %.1f%%\n",
		comma(repo1), comma(repo2), comma(diff),
		comma(gzip1), comma(gzip2), comma(gzip2-gzip1),
		comma(4767), comma(4764), comma(artifact1), artifact2-artifact1, reuse)
}

func accountContract() {
	// 73.4：JS 的 number 是 IEEE-754 双精度；Go 的 float64 同口径。
	const safeMax int64 = (1 << 53) - 1 // 9007199254740991
	const big int64 = 9007199254740993
	f := float64(big)
	back := int64(f)
	same := f == float64(int64(9007199254740992))
	mustEqInt("safeMax", int(safeMax), 9007199254740991)
	mustEqInt("float64(9007199254740993)", int(back), 9007199254740992)
	if !same {
		panic("float64 round-trip should compare equal after loss of precision")
	}

	// 73.4 分页：原始 [20 19 ... 1]，每页 5 条；第 1 页 = [20 19 18 17 16]，锚点 16。
	orig := make([]int, 0, 20)
	for i := 20; i >= 1; i-- {
		orig = append(orig, i)
	}
	page1 := pageOffset(orig, 0, 5)
	mustEqStr("page1", joinInts(page1), "[20 19 18 17 16]")
	anchor := page1[len(page1)-1]

	inserted := afterInsert(orig, 3)
	page2Insert := pageOffset(inserted, 5, 5)
	dupInsert := duplicateWith(page2Insert, page1)
	mustEqStr("page2Insert", joinInts(page2Insert), "[18 17 16 15 14]")
	mustEqStr("dupInsert", joinInts(dupInsert), "[18 17 16]")

	afterDelete := removeIDs(orig, map[int]bool{20: true, 19: true, 18: true})
	page2Delete := pageOffset(afterDelete, 5, 5)
	expectedCursor := pageCursor(orig, anchor, 5)
	missed := missingFrom(expectedCursor, page2Delete)
	mustEqStr("page2Delete", joinInts(page2Delete), "[12 11 10 9 8]")
	mustEqStr("missed", joinInts(missed), "[15 14 13]")

	cursorInsert := pageCursor(inserted, anchor, 5)
	cursorDelete := pageCursor(afterDelete, anchor, 5)
	mustEqStr("cursorInsert", joinInts(cursorInsert), "[15 14 13 12 11]")
	mustEqStr("cursorDelete", joinInts(cursorDelete), "[15 14 13 12 11]")

	fmt.Printf("[4] 契约边界 float64(9007199254740993)=%d，与 ...992 比较=%v；offset 插入 3 条重复 %s；删除 3 条漏 %s；cursor 两种均 0 重复 0 漏（%s）\n",
		back, same, joinInts(dupInsert), joinInts(missed), joinInts(cursorInsert))
}

func accountVersion() {
	// 73.5：灰度稳定键 sha256(uid) 前 8 位 % 100。
	const uid = "s735-user"
	bucket := bucketOf(uid)
	stable := 0
	for i := 0; i < 100; i++ {
		if bucketOf(uid) == bucket {
			stable++
		}
	}
	mustEqInt("stable", stable, 100)

	// K = ceil(回滚窗口 / 发布间隔) + 1。
	kDays := ceilDiv(30, 1) + 1    // 30 天窗口，按天发版
	kShort := ceilDiv(120, 10) + 1 // 2 小时窗口，10 分钟发一版
	mustEqInt("kDays", kDays, 31)
	mustEqInt("kShort", kShort, 13)

	// 按 73.5 的 1.8 MB/版本、10 万 DAU 估：31 个版本 vs 一次全量发布。
	retainedMB := float64(kDays) * 1.8
	fullGB := float64(100000) * 1.8 / 1000
	ratioPct := retainedMB / (fullGB * 1000) * 100
	mustEqFloat("retainedMB", retainedMB, 55.8)
	mustEqFloat("fullGB", fullGB, 180)
	mustEqFloat("ratioPct", ratioPct, 0.031)

	fmt.Printf("[5] 版本边界 uid=%s bucket=%d 连抽 100 次同桶 %d/100；K(30 天/1 天)=%d，K(2 小时/10 分)=%d；%d 版=%.1f MB，占一次全量 %.0f GB 的 %.3f%%\n",
		uid, bucket, stable, kDays, kShort, kDays, retainedMB, fullGB, ratioPct)
}

func accountPipeline() {
	// 73.7：浏览器实测（5 次中位数）与资源预算。
	cssRespStart, cssFCP := 2, 816
	syncParseDone, deferParseDone := 809, 7
	leftLayouts, transformLayouts := 60, 1
	badThrash, goodThrash := 100, 1
	frameBudget := 1000.0 / 60.0 // 60 Hz → 16.67 ms

	rawBytes := 1286 + 22106 + 282990
	gzipBytes := 372 + 4605 + 10378
	mustEqInt("cssDelta", cssFCP-cssRespStart, 814)
	mustEqInt("parseDelta", syncParseDone-deferParseDone, 802)
	mustEqStr("layouts", fmt.Sprintf("%d/%d", leftLayouts, transformLayouts), "60/1")
	mustEqStr("thrash", fmt.Sprintf("%d/%d", badThrash, goodThrash), "100/1")
	mustEqInt("rawBytes", rawBytes, 306382)
	mustEqInt("gzipBytes", gzipBytes, 15355)

	fmt.Printf("[6] 渲染流水线 CSS 阻塞 %d→%d ms（+%d）；同步脚本解析 %d→%d ms（+%d）；left/transform 布局 %d/%d；读写交错 %d/%d；60 Hz 帧预算 %.2f ms；首屏 3 请求 %s B → gzip %s B\n",
		cssRespStart, cssFCP, cssFCP-cssRespStart,
		deferParseDone, syncParseDone, syncParseDone-deferParseDone,
		leftLayouts, transformLayouts, badThrash, goodThrash,
		frameBudget, comma(rawBytes), comma(gzipBytes))
}

func accountGraphQL() {
	// 73.8：原理版 100 条订单 → 1+100=101 次下游调用；批量合并 2 次。
	ordersToy := 100
	bareToy := 1 + ordersToy
	batchToy := 1 + 1
	ratioToy := float64(bareToy) / float64(batchToy)

	// 生产版 20 条订单 → 20 次裸解析 vs 1 次预加载。
	ordersProd := 20
	bareProd := ordersProd
	preloadProd := 1
	ratioProd := float64(bareProd) / float64(preloadProd)
	serialMs := ordersProd * 30 // 每下游调用 30 ms，串行该是 600 ms
	measuredConcurrentMs := 36.5

	// 查询成本护栏：orders(first:100){id user{friends{id}}} → 2300 > 600。
	friendsCost := 10 * (1 + 1)
	userCost := 1 + friendsCost
	ordersCost := 100 * (1 + 1 + userCost)
	mustEqInt("bareToy", bareToy, 101)
	mustEqInt("batchToy", batchToy, 2)
	mustEqInt("ordersCost", ordersCost, 2300)
	mustEqInt("serialMs", serialMs, 600)

	fmt.Printf("[7] 聚合边界 N+1 原理版 1+%d=%d vs 批量 %d（%.1f 倍）；生产版 %d vs %d（%.0f 倍）；REST 21 请求 vs GraphQL 1；%d×30 ms 串行=%d ms（实测并发 %.1f ms）；成本 %d > 上限 600\n",
		ordersToy, bareToy, batchToy, ratioToy,
		bareProd, preloadProd, ratioProd,
		ordersProd, serialMs, measuredConcurrentMs, ordersCost)
}

func accountAI() {
	// 73.6：原理版 8 条规则命中数 vs 真实浏览器 5 组门禁。
	rules, slopHits, fixedHits := 8, 8, 0
	slopGroupsPassed, fixedGroupsPassed, groups := 0, 5, 5
	buttonHeight, minTouch := 32, 44

	mustEqInt("rules", rules, 8)
	mustEqInt("slopHits", slopHits, 8)
	mustEqInt("fixedHits", fixedHits, 0)
	mustEqInt("fixedGroupsPassed", fixedGroupsPassed, groups)

	fmt.Printf("[8] AI 辅助前端 slop lint %d/%d 命中 vs fixed %d/%d；浏览器门禁 slop %d/%d 组通过 vs fixed %d/%d；触控 #open %d px < %d px\n",
		slopHits, rules, fixedHits, rules,
		slopGroupsPassed, groups, fixedGroupsPassed, groups,
		buttonHeight, minTouch)
}

func comma(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
