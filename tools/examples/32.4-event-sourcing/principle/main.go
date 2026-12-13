package main

import (
	"fmt"
	"time"
)

// Event 是一条不可改的事实；Seq 是它在同一条流里的序号。
type Event struct {
	Seq   int
	Type  string
	Delta int
}

// Snapshot 是某序号处算好的状态副本，用来跳过前面的事件。
type Snapshot struct {
	Seq     int
	Balance int
}

// Rebuild 是回放的核心：从快照往后，把每条事件的增量折叠进状态。
// 只做计算，不发消息、不写外部系统——重放因此不会重复副作用。
func Rebuild(snap Snapshot, evs []Event) int {
	balance := snap.Balance
	for _, e := range evs {
		if e.Seq <= snap.Seq {
			continue
		}
		balance += e.Delta
	}
	return balance
}

func makeEvents(n int) []Event {
	evs := make([]Event, n)
	for i := range evs {
		delta := 1
		if i%7 == 0 { // 固定规律，保证每次回放结果相同
			delta = -3
		}
		evs[i] = Event{Seq: i + 1, Type: "delta", Delta: delta}
	}
	return evs
}

// bench 跑 7 次取最小值：计时噪声只可能把时间变大，最小值最接近纯计算耗时。
func bench(snap Snapshot, evs []Event) (int, time.Duration) {
	got, best := 0, time.Duration(1<<63-1)
	for i := 0; i < 7; i++ {
		start := time.Now()
		got = Rebuild(snap, evs)
		if d := time.Since(start); d < best {
			best = d
		}
	}
	return got, best
}

func ms(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

func main() {
	small := []Event{{1, "deposit", 100}, {2, "withdraw", -30}, {3, "deposit", 30}}
	fmt.Printf("三条事件 +100/-30/+30 的回放余额 = %d\n\n", Rebuild(Snapshot{}, small))

	evs := makeEvents(200000)
	full, fullDur := bench(Snapshot{}, evs)

	fmt.Printf("%-14s %10s %12s %10s\n", "快照位置", "需回放条数", "耗时(ms)", "余额")
	rows := []struct {
		name string
		snap Snapshot
	}{
		{"0%（无快照）", Snapshot{Seq: 0, Balance: 0}},
		{"50%", Snapshot{Seq: 100000, Balance: Rebuild(Snapshot{}, evs[:100000])}},
		{"90%", Snapshot{Seq: 180000, Balance: Rebuild(Snapshot{}, evs[:180000])}},
		{"99%", Snapshot{Seq: 198000, Balance: Rebuild(Snapshot{}, evs[:198000])}},
	}
	tail90 := 0
	for _, r := range rows {
		got, dur := bench(r.snap, evs[r.snap.Seq:]) // 跳过快照之前的事件，只回放尾部
		if r.snap.Seq == 0 {
			got, dur = full, fullDur // 全量只测一次，表格与结论用同一个数
		}
		if r.name == "90%" {
			tail90 = got
		}
		fmt.Printf("%-14s %10d %12.3f %10d\n", r.name, len(evs)-r.snap.Seq, ms(dur), got)
	}
	fmt.Printf("\n全量结果=%d，90%% 快照结果=%d，一致：%t\n", full, tail90, full == tail90)

	perEvent := float64(fullDur.Nanoseconds()) / float64(len(evs)) // 纯内存基准，ns/条
	fmt.Printf("全量耗时=%.3f ms，单条约 %.2f ns（纯内存基准，仅作比例参照）\n", ms(fullDur), perEvent)
	const prodPerEventNs = 50000 // 50µs：含 DB 读 + JSON 反序列化的假设值，非本机实测
	const rto = 30.0             // 秒：恢复时间目标
	fmt.Printf("假设生产单条 50µs（DB 读 + 反序列化），RTO=%.0f 秒 → 快照间隔 ≤ %.0f 条\n", rto, rto*1e9/prodPerEventNs)
}
