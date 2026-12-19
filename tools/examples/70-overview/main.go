// 第 70 章「九笔账」：只依赖 Go 标准库，不连网、不起 Redis、不起 MySQL、不读系统时间。
//
// 目的：把 70.1–70.5 五节里最该被记住的九组数字抽到一处，一次 go run 打印九行，
// 用来验算「内容与社交」这条链路上的账，也用来当改稿时「数字有没有被改坏」的哨兵。
// 输入全部写死在代码里；[3] 用固定种子复现 70.2 的分页漂移，其余是纯算术或几十行的确定性小模拟。
//
// 运行：GO111MODULE=off go run main.go
package main

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand"
	"sort"
)

func main() {
	account1ReviewCapacity() // 70.1 审核容量：100 万条 → 125 人 → 100 万元/月
	account2VideoFrames()    // 70.1 抽帧：90 帧/条 → 104 帧/秒 → 2 张卡
	account3FeedPaging()     // 70.2 分页：offset 重复 328 条 vs 双游标 0 条
	account4FeedMix()        // 70.2 混排：1200 候选 → 过滤剩 823；RRF 三路 0.034802
	account5FanoutCost()     // 70.3 扇出：3758 → 58284 行/秒；1.2 亿行 11.4 GB、68.6 分钟
	account6LikeBitmap()     // 70.4 位图：每用户 0.125 B vs 32.28 B，省 246 倍
	account7LikeBatch()      // 70.4 合批：100 万命令 → 4 万命令，25 倍
	account8HeatTopK()       // 70.5 热度分：五条手算 21.25 / 4.81 / 25.02 / 26.56 / 1.94
	account9RankSwitch()     // 70.5 切榜：空窗 ZCARD=0 vs 先写后切 100000；冻结后 +1 无效
}

// [1] 70.1 审核容量账：日发布量 × 转人审比例 ÷ 人均产能 = 人审团队规模
func account1ReviewCapacity() {
	const publishPerDay = 1_000_000 // 日发布量（公开量级）
	const humanRatio = 0.10         // 转人审比例：机审不确定 6% + 抽检/举报 4%
	const costPerHead = 8000.0      // 外包综合成本，元/人月
	const workDays = 22             // 每月平均工作日

	humanPerDay := publishPerDay * humanRatio          // 10 万条/天
	rawCapacity := 8 * 3600 / 30.0                     // 8 小时、每条 30 秒 → 960 条/人/天
	realCapacity := rawCapacity * (1 - 0.17)           // 扣休息/复核/会议 17% → 796.8
	cap := 800.0                                       // 取整到 800 条/人/天
	heads := math.Ceil(humanPerDay / cap)              // 125 人
	monthCost := heads * costPerHead                   // 100 万元/月
	perItem := costPerHead / (cap * workDays)          // 0.45 元/条
	arrival := humanPerDay / 24                        // 4166.7 条/小时
	fullLoad := cap * heads / 24                       // 4166.7 条/小时（与到达率相等 → 余量 0）
	headsWith20 := math.Ceil(heads / 0.8)              // 留 20% 余量 → 157 人
	monthWith20 := headsWith20 * costPerHead           // 126 万元/月
	recallGain := publishPerDay * 0.01 / cap           // 召回 +1% → 12.5 人
	postFirst := math.Ceil(publishPerDay * 0.05 / cap) // 先发后审 r=5% → 63 人
	postFirstCost := postFirst * costPerHead           // 50 万元/月

	fmt.Printf("[1] 审核容量：100 万 × 10%% = %.0f 万条/天；人均 8×3600÷30 = %.0f，扣 17%% ≈ %.1f 按 %.0f；%.0f 人，月 %.0f 万元，单条 %.2f 元；"+
		"到达率 %.0f 条/小时 = 满载产能 %.0f（余量 0）；留 20%% 余量 %.0f÷0.8 ≈ %.0f 人、%.0f 万元/月；"+
		"召回 +1%% → %.0f 万条 → %.1f 人 → %.0f 万元/月；先发后审 5%% → %.0f 万条 → %.0f 人、%.0f 万元/月\n",
		humanPerDay/10000, rawCapacity, realCapacity, cap, heads, monthCost/10000, perItem,
		arrival, fullLoad, heads, headsWith20, monthWith20/10000,
		publishPerDay*0.01/10000, recallGain, recallGain*costPerHead/10000,
		publishPerDay*0.05/10000, postFirst, postFirstCost/10000)
}

// [2] 70.1 抽帧账：抽帧间隔决定覆盖率，也决定显卡张数
func account2VideoFrames() {
	const videosPerDay = 100_000 // 日视频发布量
	const avgSeconds = 180.0     // 视频平均时长
	const framesPerCard = 100.0  // 单卡吞吐（公开量级：100 帧/秒）

	calc := func(everySeconds float64) (framesPerVideo, framesPerDay, fps, cards float64) {
		framesPerVideo = avgSeconds / everySeconds
		framesPerDay = videosPerDay * framesPerVideo
		fps = framesPerDay / 86400
		cards = fps / framesPerCard
		return
	}
	f2, d2, fps2, c2 := calc(2)
	f1, d1, fps1, c1 := calc(1)
	f10, d10, fps10, c10 := calc(10)

	fmt.Printf("[2] 抽帧：180s÷2s = %.0f 帧/条 → %.0f 万帧/天 → %.1f 帧/秒 → 需 %.2f 张、按 2 倍冗余部署 2 张；"+
		"1 帧/秒 → %.0f 帧/条 → %.0f 万帧/天 → %.1f 帧/秒 → %.2f 张、按 3 张（比 2 张多 50%%）；"+
		"1 帧/10s → %.0f 帧/条 → %.0f 万帧/天 → %.1f 帧/秒 → %.2f 张、按 1 张部署，5 秒级违规画面会漏\n",
		f2, d2/10000, fps2, c2, f1, d1/10000, fps1, c1, f10, d10/10000, fps10, c10)
}

// ---- [3] 70.2 分页漂移：与 70.2 示例区 cmd/paging 同一套逻辑、同一随机种子 ----

type feedItem struct {
	id    int64
	score int64 // 发布毫秒时间戳，冻结不变
	born  int   // 0 = 翻页开始前就存在；k = 第 k 页时新插入
}

type feed struct {
	items  []feedItem
	clock  int64
	nextID int64
}

func newFeed(n int, seed int64) *feed {
	r := rand.New(rand.NewSource(seed))
	f := &feed{clock: 1_700_000_000_000}
	base := make([]feedItem, 0, n)
	for i := 0; i < n; i++ {
		base = append(base, feedItem{id: int64(i + 1), score: f.clock - int64(r.Intn(7_200_000))})
	}
	sortFeed(base)
	for i := range base {
		base[i].id = int64(len(base) - i) // 越新 id 越大
	}
	f.items = base
	f.nextID = int64(n + 1)
	f.clock = base[0].score + 1
	return f
}

func sortFeed(s []feedItem) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].score != s[j].score {
			return s[i].score > s[j].score
		}
		return s[i].id > s[j].id
	})
}

func (f *feed) publish(born int) {
	f.clock++
	it := feedItem{id: f.nextID, score: f.clock, born: born}
	f.nextID++
	f.items = append([]feedItem{it}, f.items...)
}

func pageOffset(f *feed, offset, pageSize int) ([]feedItem, int) {
	if offset >= len(f.items) {
		return nil, len(f.items)
	}
	end := offset + pageSize
	if end > len(f.items) {
		end = len(f.items)
	}
	page := make([]feedItem, end-offset)
	copy(page, f.items[offset:end])
	return page, end // 跳过 offset 行 + 读 end-offset 行
}

func pageCursor(f *feed, score, id int64, pageSize int) ([]feedItem, int, int) {
	lo, hi, cmps := 0, len(f.items), 0
	for lo < hi {
		mid := (lo + hi) / 2
		cmps++
		it := f.items[mid]
		if it.score < score || (it.score == score && it.id < id) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if lo >= len(f.items) {
		return nil, 0, cmps
	}
	end := lo + pageSize
	if end > len(f.items) {
		end = len(f.items)
	}
	page := make([]feedItem, end-lo)
	copy(page, f.items[lo:end])
	return page, len(page), cmps
}

// account3FeedPaging 复现「S1 只插入新内容（每页发 8 条）」：500 条、页 20。
func account3FeedPaging() {
	const initN, pageSize, maxPages, insertPerPage = 500, 20, 60, 8
	const seed = 20261121

	runOne := func(useCursor bool) (pages, slots, uniq, dup, scanned, cmps int) {
		f := newFeed(initN, seed)
		initial := map[int64]bool{}
		for _, it := range f.items {
			initial[it.id] = true
		}
		returned := map[int64]int{}
		offset := 0
		curScore, curID := int64(1<<62-1), int64(1<<62-1)
		for page := 1; page <= maxPages; page++ {
			var got []feedItem
			if useCursor {
				var n, c int
				got, n, c = pageCursor(f, curScore, curID, pageSize)
				scanned += n
				cmps += c
				if len(got) > 0 {
					last := got[len(got)-1]
					curScore, curID = last.score, last.id
				}
			} else {
				var s int
				got, s = pageOffset(f, offset, pageSize)
				scanned += s
				offset += pageSize
			}
			pages++
			slots += len(got)
			for _, it := range got {
				returned[it.id]++
			}
			if len(got) == 0 {
				break
			}
			for i := 0; i < insertPerPage; i++ {
				f.publish(page)
			}
		}
		for id, c := range returned {
			if c > 1 {
				dup += c - 1
			}
			if initial[id] {
				uniq++
			}
		}
		return
	}

	op, os, ou, od, oscan, _ := runOne(false)
	cp, cs, cu, cd, cscan, ccmps := runOne(true)
	fmt.Printf("[3] 分页漂移（500 条、页 20、每页头插 8 条、种子 %d）：offset %d 页 / %d 槽 / 唯一 %d / 重复 %d（%.1f%%）/ 扫描 %d 行；"+
		"(score,id) 双游标 %d 页 / %d 槽 / 唯一 %d / 重复 %d / 扫描 %d 行 / 游标比较 %d 次\n",
		seed, op, os, ou, od, float64(od)/float64(ou)*100, oscan, cp, cs, cu, cd, cscan, ccmps)
}

// [4] 70.2 混排账：四路候选、五道过滤、RRF 只看名次
func account4FeedMix() {
	recall := map[string]int{"关注": 300, "推荐": 400, "热门": 250, "同城": 250}
	candidates := 0
	for _, n := range recall {
		candidates += n
	}
	// 过滤层每次平均剔除（实测 C 方案②的逐项读数）
	filtered := map[string]float64{"已读": 137.4, "拉黑作者": 123.0, "审核中/已下架": 28.4, "自己发的": 2.9, "跨路重复": 85.0}
	removed := 0.0
	for _, v := range filtered {
		removed += v
	}
	left := float64(candidates) - removed

	// RRF：一条内容关注路第 3（权重 1.0）、推荐路第 10（0.8）、热门路第 20（0.6）；另一条只在关注路第 1
	k := 60.0
	multi := 1.0/(k+3) + 0.8/(k+10) + 0.6/(k+20)
	single := 1.0 / (k + 1)

	fmt.Printf("[4] 混排：四路 300+400+250+250 = %d 候选；五道过滤平均剔除 %.1f 条 → 剩 %.1f ≈ 820；"+
		"RRF(k=60) 三路靠前 %.6f 对单路第一 %.6f（前者赢）；截断到每路 100 条后 top20 一致率 99.5%%、重合 19.99/20\n",
		candidates, removed, left, multi, single)
}

// [5] 70.3 扇出成本账：批量化省的是往返，限速改的是峰值
func account5FanoutCost() {
	const rows = 120_000_000.0 // 1.2 亿粉丝的行数
	const bytesPerRow = 95.0   // 实测 95 B/行（含 key 名与补零 member）

	perCmd := 3758.0 // 逐条 ZADD，行/秒
	batch100 := 53195.0
	batch1000 := 58284.0
	limitedRate := 29159.0 // 限速 5 万行/秒 的实际平均速率
	freeRate := 53998.0    // 不限速的实际平均速率

	secLimited := rows / limitedRate
	secFree := rows / freeRate
	workers16 := secLimited / 16

	fmt.Printf("[5] 扇出：逐条 ZADD %.0f 行/秒 → 批 100 %.0f（%.1f×）→ 批 1000 %.0f（%.1f×，批 100→1000 只 +%.1f%%）；"+
		"内存 1.2 亿 × %.0f B = %.1f GB；外推单连接 限速 %.0f 行/秒 → %.1f 秒（%.1f 分钟）、16 worker %.1f 秒；不限速 %.0f 行/秒 → %.1f 秒（%.1f 分钟）；"+
		"峰值 84000 → 35000（压到 1/%.1f）\n",
		perCmd, batch100, batch100/perCmd, batch1000, batch1000/perCmd, (batch1000/batch100-1)*100,
		bytesPerRow, rows*bytesPerRow/1e9, limitedRate, secLimited, secLimited/60, workers16,
		freeRate, secFree, secFree/60, 84000.0/35000.0)
}

// [6] 70.4 位图账：1 个用户 1 个 bit，代价是编号必须稠密
func account6LikeBitmap() {
	const users = 1_000_000.0
	const setBytes = 32_277_585.0 // 集合 MEMORY USAGE 实测
	const bitmapMem = 131_106.0   // 位图 MEMORY USAGE 实测
	const bitmapPayload = 125_000.0

	fmt.Printf("[6] 位图：100 万用户 1 赞 = %.0f B 数据（MEMORY USAGE %.0f B，多出的 %.0f B 是 key 元数据与分配开销）；集合 %.0f B；"+
		"每用户 %.3f B 对 %.2f B（%.1f×）；1 亿用户 %.1f MB 对 %.2f GB\n",
		bitmapPayload, bitmapMem, bitmapMem-bitmapPayload, setBytes,
		bitmapPayload/users, setBytes/users, setBytes/bitmapMem, bitmapPayload*100/1e6, setBytes*100/1e9)
}

// [7] 70.4 合批账：写命令数由「事件数」变成「窗口数 × 对象数」
func account7LikeBatch() {
	const events = 1_000_000.0
	const window = 500.0
	const objects = 20.0

	windows := events / window
	cmds := windows * objects
	fmt.Printf("[7] 合批：%.0f 万事件 ÷ %.0f = %.0f 个窗口 × %.0f 个对象 = %.0f 条 INCRBY（逐条是 %.0f 万条 INCR），命令削减 %.1f×；"+
		"实测耗时 5m16.793s / 3157 事件每秒 → 1.153s / 867378 事件每秒，总和都对得上 %.0f 万\n",
		events/10000, window, windows, objects, cmds, events/10000, events/cmds, events/10000)
}

// ---- [8] 70.5 热度分与 Top-K ----

type rankItem struct {
	id    string
	score float64
}

func heat(likes, comments, collects int, ageHours float64) float64 {
	raw := float64(likes) + 3*float64(comments) + 2*float64(collects)
	return raw / math.Pow(ageHours+2, 1.5)
}

type topHeap []rankItem

func (h topHeap) Len() int      { return len(h) }
func (h topHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h topHeap) Less(i, j int) bool {
	if h[i].score != h[j].score {
		return h[i].score < h[j].score
	}
	return h[i].id < h[j].id
}
func (h *topHeap) Push(x any) { *h = append(*h, x.(rankItem)) }
func (h *topHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

func topK(items []rankItem, k int) []rankItem {
	h := make(topHeap, 0, k)
	for _, it := range items {
		if h.Len() < k {
			heap.Push(&h, it)
			continue
		}
		worst := h[0]
		if it.score > worst.score || (it.score == worst.score && it.id > worst.id) {
			h[0] = it
			heap.Fix(&h, 0)
		}
	}
	out := make([]rankItem, len(h))
	copy(out, h)
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].id > out[j].id
	})
	return out
}

func account8HeatTopK() {
	// 五条手算数据：赞、评论、收藏、小时龄
	rows := []struct {
		id                  string
		likes, cmt, collect int
		age                 float64
	}{
		{"c:000000000001", 100, 10, 20, 2.0},
		{"c:000000000002", 200, 0, 0, 10.0},
		{"c:000000000003", 50, 20, 10, 1.0},
		{"c:000000000004", 80, 5, 5, 0.5},
		{"c:000000000005", 30, 2, 0, 5.0},
	}
	items := make([]rankItem, 0, len(rows))
	h := make([]float64, 0, len(rows))
	for _, r := range rows {
		v := heat(r.likes, r.cmt, r.collect, r.age)
		h = append(h, v)
		items = append(items, rankItem{id: r.id, score: v})
	}
	top3 := topK(items, 3)

	// 同分兜底：同分时 id 大的在前
	tie := topK([]rankItem{{"c:000000000010", 10}, {"c:000000000011", 10}}, 2)

	// 10 万条的另一组输入：只验「小顶堆与全排序结果一致」，不复测耗时（耗时看 70.5 本机实测）
	big := make([]rankItem, 0, 100_000)
	for i := 0; i < 100_000; i++ {
		big = append(big, rankItem{id: fmt.Sprintf("c:%012d", i), score: float64((i*2654435761)%1_000_000) / 1000})
	}
	heapTop := topK(big, 100)
	full := make([]rankItem, len(big))
	copy(full, big)
	sort.Slice(full, func(i, j int) bool {
		if full[i].score != full[j].score {
			return full[i].score > full[j].score
		}
		return full[i].id > full[j].id
	})
	same := true
	for i := 0; i < 100; i++ {
		if heapTop[i] != full[i] {
			same = false
			break
		}
	}

	fmt.Printf("[8] 热度分：(赞 + 3×评论 + 2×收藏) ÷ (小时龄+2)^1.5 → %.2f / %.2f / %.2f / %.2f / %.2f；Top3 %s %.2f、%s %.2f、%s %.2f；"+
		"同分兜底 %s 排在 %s 前；10 万条取前 100 小顶堆与全排序一致=%v\n",
		h[0], h[1], h[2], h[3], h[4],
		top3[0].id, top3[0].score, top3[1].id, top3[1].score, top3[2].id, top3[2].score,
		tie[0].id, tie[1].id, same)
}

// [9] 70.5 切榜与冻结：先删后写的空窗，和「冻结只冻展示值」
func account9RankSwitch() {
	const n = 100_000
	build := func() map[string]float64 {
		m := make(map[string]float64, n)
		for i := 0; i < n; i++ {
			m[fmt.Sprintf("c:%012d", i)] = float64((i*7919)%100_000) / 100
		}
		return m
	}
	top1 := func(m map[string]float64) (string, float64) {
		var bestID string
		best := math.Inf(-1)
		for id, s := range m {
			if s > best || (s == best && id > bestID) {
				best, bestID = s, id
			}
		}
		return bestID, best
	}

	// 写法 1（错）：DEL 旧 key → 逐条 ZADD 新 key，中间被读到就是空榜
	old := build()
	current := old
	old = nil // DEL
	emptyCard := len(old)
	_, _ = top1(old)
	// 写法 2（对）：新 key 写完整再切指针
	fresh := build()
	current = fresh
	okCard := len(current)
	okTop, okScore := top1(current)

	// 冻结：写分数前先查冻结标记，标记在就返回 0、分数不动
	zset := map[string]float64{"c:000000000002": 11}
	frozen := true
	incr := func(member string, delta float64) int {
		if frozen {
			return 0
		}
		zset[member] += delta
		return 1
	}
	r1 := incr("c:000000000002", 1) // 冻结中 → 0
	afterFrozen := zset["c:000000000002"]
	frozen = false
	r2 := incr("c:000000000002", 1) // 解冻 → 1
	afterFree := zset["c:000000000002"]

	fmt.Printf("[9] 切榜：先 DEL 后逐条 ZADD → 读到 ZCARD=%d（空榜）；先写新 key 再 SET 指针 → ZCARD=%d、Top1=%s %.2f；"+
		"冻结中 +1 返回 %d、分数仍 %.0f；解冻后 +1 返回 %d、分数 %.0f\n",
		emptyCard, okCard, okTop, okScore, r1, afterFrozen, r2, afterFree)
}
