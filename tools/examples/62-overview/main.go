// 第 62 章 实时计算与流处理 · 概论：七笔账。
// 只用 Go 标准库：不读文件、不联网、不取系统时间、不用随机数；
// 输入全部写死在 main 里，跑多少遍都是同样七行。
package main

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
)

func main() {
	// [1] 62.0 Flink 上手：24 个词、每 5 条一次快照、第 15 条崩溃。
	vocab := [4]string{"hello", "spark", "flink", "world"}
	counts := map[string]int{}
	snapAt10 := map[string]int{}
	for i := 1; i <= 24; i++ {
		w := vocab[(i-1)%4]
		counts[w]++
		if i == 10 {
			for k, v := range counts {
				snapAt10[k] = v
			}
		}
	}
	replay := 24 - 10 // 从快照 offset=10 恢复，重放 11..24
	totalProcessed := 15 + replay

	// [2] 62.1 流处理模型与时间语义：10 条事件，处理时间 / 事件时间 + 30s / +300s。
	et := []int{10, 25, 65, 40, 130, 55, 190, 100, 250, 5}
	arr := []int{12, 28, 70, 85, 132, 140, 195, 200, 255, 260}
	proc := []int{}
	for i := 0; i < len(et); i++ {
		proc = inc(proc, arr[i]/60)
	}
	et30, drop30 := watermarkRun(et, arr, 30)
	et300, drop300 := watermarkRun(et, arr, 300)

	// [3] 62.2 窗口与水位线：12 条事件、10s 滚动窗口，delay=0 / 5 / 20。
	ev := []event62{
		{"A2", 2, 2}, {"A4", 4, 4}, {"A14", 14, 15}, {"A11", 11, 16},
		{"B3", 3, 17}, {"B12", 12, 18}, {"A19", 19, 19}, {"A9", 9, 24},
		{"A21", 21, 22}, {"B22", 22, 23}, {"A33", 33, 34}, {"B35", 35, 36},
	}
	w0, d0 := windowRun(ev, 0)
	w5, d5 := windowRun(ev, 5)
	w20, d20 := windowRun(ev, 20)

	// [4] 62.3 状态管理与容错：两条通道各 8 条，barrier 插在第 4 条之后。
	ch0 := []byte{'A', 'A', 'B', 'A', 'B', 'B', 'A', 'B'}
	ch1 := []byte{'A', 'B', 'B', 'A', 'A', 'B', 'A', 'B'}
	ch0Head := countBytes(ch0[:4])
	aligned := countBytes(append(append([]byte{}, ch0[:4]...), ch1[:4]...))
	unaligned := ch0Head
	inFlight := len(ch1[:4])
	alignedBuffer := len(ch0[4:6])
	final := countBytes(append(append([]byte{}, ch0...), ch1...))

	// [5] 62.4 Exactly-once：20 条事件，每 5 条一个 checkpoint。
	eo := runExactlyOnce()

	// [6] 62.5 Flink 与 Kafka Streams：10 个 key、1000 条事件。
	keys := []keyLoad{{"K1", 601}, {"K2", 180}, {"K3", 100}, {"K4", 17}, {"K5", 17},
		{"K6", 17}, {"K7", 17}, {"K8", 17}, {"K9", 17}, {"K10", 17}}
	fl2, fl4 := loadBy(keys, 2, true), loadBy(keys, 4, true)
	kf2 := loadBy(keys, 2, false)
	moved := 0
	for _, k := range keys {
		if flinkTask(hashKey(k.name), 2) != flinkTask(hashKey(k.name), 4) {
			moved++
		}
	}

	// [7] 62.6 实时数仓：9 条订单事件，去重 + 迟到退款 + upsert。
	gross, net, appendRows, appendGross, appendNet := runWarehouse()

	fmt.Printf("[1] Flink 上手：24 个词（hello/spark/flink/world 各 6）；快照 offset=5 hello=2 spark=1 flink=1 world=1；offset=10 hello=%d spark=%d flink=%d world=%d；第 15 条崩溃 → 从 offset=10 恢复，重放 %d 条，两轮共处理 %d 次（多 %d 次）\n",
		snapAt10["hello"], snapAt10["spark"], snapAt10["flink"], snapAt10["world"], replay, totalProcessed, totalProcessed-24)
	fmt.Printf("[2] 时间语义：10 条事件；按处理时间 %s；事件时间+30s %s（%d 条，丢 %d 条）；+300s %s（%d 条，丢 %d 条）\n",
		join(proc), join(et30), sum(et30), drop30, join(et300), sum(et300), drop300)
	fmt.Printf("[3] 窗口与水位线：12 条事件 / 10s 滚动窗；delay=0 → %s（丢 %d 条）；delay=5 → %s（丢 %d 条）；delay=20 → %s（丢 %d 条）\n",
		join(w0), d0, join(w5), d5, join(w20), d20)
	fmt.Printf("[4] 状态与容错：两条通道各 8 条、barrier 在第 4 条后；对齐快照 A=%d B=%d（缓冲 %d 条），非对齐快照 A=%d B=%d + 在途 %d 条；两条路都重放 8 条、最终 A=%d B=%d\n",
		aligned['A'], aligned['B'], alignedBuffer, unaligned['A'], unaligned['B'], inFlight, final['A'], final['B'])
	fmt.Printf("[5] Exactly-once：20 条 / 每 5 条一个 checkpoint；at-least-once 崩在 7 → %d（+%d）；2PC 三种正确时机 → %d/%d/%d；commit 早于 checkpoint → %d（+%d）\n",
		eo[0], eo[0]-20, eo[1], eo[2], eo[3], eo[4], eo[4]-20)
	fmt.Printf("[6] 引擎选型：10 key / 1000 事件，K1=%d（%.1f%%）；Flink P=2 负载 %d/%d，P=4 负载 %s；Kafka P=2 负载 %d/%d；2→4 迁移 %d/%d 个 key\n",
		keys[0].events, float64(keys[0].events)/10.0, fl2[0], fl2[1], join(fl4), kf2[0], kf2[1], moved, len(keys))
	fmt.Printf("[7] 实时数仓：9 条事件 → 7 个窗口，gross=%d net=%d；append-only 反例写入 %d 行，gross=%d net=%d（多 %d）\n",
		gross, net, appendRows, appendGross, appendNet, appendGross-gross)
}

func inc(a []int, idx int) []int {
	for len(a) <= idx {
		a = append(a, 0)
	}
	a[idx]++
	return a
}

func join(a []int) string {
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, "/")
}

func sum(a []int) int {
	s := 0
	for _, v := range a {
		s += v
	}
	return s
}

// watermarkRun 按 62.1 的规则跑一遍：水位 = 已见最大事件时间 - delay，
// 窗口终点 <= 水位就关闭，关窗后到达的事件丢弃；流结束时剩下的按所在窗口输出。
func watermarkRun(et, arr []int, delay int) ([]int, int) {
	if len(et) != len(arr) {
		panic("et 与 arr 必须等长")
	}
	counts := map[int]int{}
	closed := map[int]bool{}
	maxET := -1
	dropped := 0
	for i := range et {
		if et[i] > maxET {
			maxET = et[i]
		}
		wm := maxET - delay
		for s := 0; s < 300; s += 60 {
			if !closed[s] && s+60 <= wm {
				closed[s] = true
			}
		}
		s := et[i] / 60 * 60
		if closed[s] {
			dropped++
			continue
		}
		counts[s]++
	}
	out := []int{}
	for s := 0; s < 300; s += 60 {
		if counts[s] > 0 {
			out = append(out, counts[s])
		}
	}
	return out, dropped
}

type event62 struct {
	id      string
	ts, arr int
}

// windowRun 按 62.2 的规则跑：10s 滚动窗口，delay 秒水位延迟。
func windowRun(events []event62, delay int) ([]int, int) {
	order := append([]event62(nil), events...)
	sort.Slice(order, func(i, j int) bool { return order[i].arr < order[j].arr })
	counts := map[int]int{}
	closed := map[int]bool{}
	emitted := map[int]bool{}
	maxTS := -1
	dropped := 0
	closeUntil := func(wm int) {
		for s := 0; s <= 40; s += 10 {
			if !closed[s] && s+10 <= wm {
				closed[s] = true
				emitted[s] = true
			}
		}
	}
	for _, e := range order {
		if e.ts > maxTS {
			maxTS = e.ts
		}
		closeUntil(maxTS - delay)
		w := e.ts / 10 * 10
		if closed[w] {
			dropped++
			continue
		}
		counts[w]++
	}
	out := []int{}
	for s := 0; s <= 40; s += 10 {
		if emitted[s] || counts[s] > 0 {
			out = append(out, counts[s])
		}
	}
	return out, dropped
}

func countBytes(b []byte) map[byte]int {
	m := map[byte]int{}
	for _, x := range b {
		m[x]++
	}
	return m
}

// runExactlyOnce 按 62.4 的五种崩溃/提交时机各跑一遍，返回 sink 最终可见条数。
func runExactlyOnce() [5]int {
	var out [5]int
	// 1) at-least-once，写完第 7 条崩溃：可见 7 条，恢复回 checkpoint 5，重放 6..20。
	out[0] = 7 + (20 - 5)
	// 2) 2PC，第 10 条时 checkpoint 10 未完成：staged 6..10 被 abort，重放 6..20。
	out[1] = 5 + (20 - 5)
	// 3) checkpoint 10 完成、commit 之前崩溃：按快照补提交 6..10，再重放 11..20。
	out[2] = 10 + (20 - 10)
	// 4) commit 已生效：重复 commit 为空操作，再重放 11..20。
	out[3] = 10 + (20 - 10)
	// 5) commit 早于 checkpoint 完成：tx-2 已可见，但恢复回到 checkpoint 5，6..20 再写一遍。
	out[4] = 10 + (20 - 5)
	return out
}

type keyLoad struct {
	name   string
	events int
}

const maxParallelism = 8

func hashKey(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

func flinkTask(hv uint32, p int) int {
	kg := int(hv % maxParallelism)
	return kg / (maxParallelism / p)
}

func kafkaPartition(hv uint32, p int) int { return int(hv % uint32(p)) }

func loadBy(keys []keyLoad, p int, flink bool) []int {
	load := make([]int, p)
	for _, k := range keys {
		hv := hashKey(k.name)
		if flink {
			load[flinkTask(hv, p)] += k.events
		} else {
			load[kafkaPartition(hv, p)] += k.events
		}
	}
	return load
}

type order struct {
	id, user, status string
	amount, et, arr  int
	version          int
}

var regionOf = map[string]string{"u1": "east", "u2": "east", "u3": "west", "u4": "west"}

var orders9 = []order{
	{"o1", "u1", "paid", 100, 10, 12, 1},
	{"o2", "u3", "paid", 200, 15, 16, 1},
	{"o3", "u2", "paid", 50, 65, 70, 1},
	{"o4", "u4", "paid", 300, 80, 82, 1},
	{"o1", "u1", "paid", 100, 10, 100, 1}, // 重复投递：同版本，丢弃
	{"o5", "u1", "paid", 120, 130, 132, 1},
	{"o2", "u3", "refunded", 200, 15, 150, 2}, // 迟到退款：版本更高，覆盖
	{"o6", "u3", "paid", 80, 190, 195, 1},
	{"o7", "u2", "paid", 70, 250, 252, 1},
}

type winRow struct {
	start, gross, net int
	region            string
}

// runWarehouse 按 62.6 的原理版跑：同订单只留最高版本，窗口结果按主键覆盖；
// 另留一份 append-only 列表复现小周大屏上的错数。
func runWarehouse() (gross, net, appendRows, appendGross, appendNet int) {
	latest := map[string]order{}
	olap := map[string]winRow{}
	appendRowsList := []winRow{}
	for _, o := range orders9 {
		if old, ok := latest[o.id]; ok && o.version <= old.version {
			continue
		}
		latest[o.id] = o
		start := o.et / 60 * 60
		region := regionOf[o.user]
		g, n := 0, 0
		for _, x := range latest {
			if x.et/60*60 != start || regionOf[x.user] != region {
				continue
			}
			g += x.amount
			if x.status == "paid" {
				n += x.amount
			}
		}
		row := winRow{start, g, n, region}
		olap[fmt.Sprintf("%d|%s", start, region)] = row
		appendRowsList = append(appendRowsList, row)
	}
	for _, r := range olap {
		gross += r.gross
		net += r.net
	}
	for _, r := range appendRowsList {
		appendGross += r.gross
		appendNet += r.net
	}
	return gross, net, len(appendRowsList), appendGross, appendNet
}
