// 35.6 熔断与降级 的配套演示。
//
// 四段输出：
//
//	① 三态熔断器在 200 QPS、下游 2s–6s 全挂时的放行/拒绝/延迟
//	② 低流量接口（1 QPS）漏配最小请求数，一次偶发超时换来多久的拒绝
//	③ 推荐服务超时后，带标记的降级响应长什么样
//	④ 把 onexmesh 的概率熔断公式逐行抄出来，代入三组窗口
//
// 全部用虚拟时钟和固定输入，没有随机数，重跑逐字一致。
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

// ---------- ① 三态熔断器 ----------

type State int

const (
	Closed State = iota
	Open
	HalfOpen
)

func (s State) String() string {
	return [...]string{"closed", "open", "half-open"}[s]
}

type bucket struct{ total, fail int }

// Breaker 是 10 个 100ms 桶 = 1s 滑动窗口的三态熔断器。
type Breaker struct {
	buckets     [10]bucket
	lastRoll    int64
	state       State
	openedAt    int64
	halfInFlt   int // 半开态在途探测数；只允许 1 个
	halfOK      int // 半开态连续成功数
	minRequests int
	failRate    float64
	openFor     int64
	halfOpenMax int
	transitions []string
}

func NewBreaker(minRequests int, failRate float64, openFor int64, halfOpenMax int) *Breaker {
	return &Breaker{
		state:       Closed,
		minRequests: minRequests,
		failRate:    failRate,
		openFor:     openFor,
		halfOpenMax: halfOpenMax,
	}
}

// roll 把已经离开窗口的桶清零，窗口随之向前滑动。
func (b *Breaker) roll(now int64) {
	cur := now / 100 * 100
	if b.lastRoll == 0 {
		b.lastRoll = cur
		return
	}
	for b.lastRoll < cur {
		b.lastRoll += 100
		b.buckets[(b.lastRoll/100)%10] = bucket{}
	}
}

func (b *Breaker) stats() (total, fail int) {
	for _, bk := range b.buckets {
		total += bk.total
		fail += bk.fail
	}
	return
}

// Allow 决定这次请求要不要真的发出去。false 表示 0ms 快速失败。
func (b *Breaker) Allow(now int64) bool {
	b.roll(now)
	switch b.state {
	case Open:
		if now-b.openedAt < b.openFor {
			return false
		}
		b.state = HalfOpen
		b.halfInFlt, b.halfOK = 1, 0
		b.transitions = append(b.transitions, fmt.Sprintf("%5dms open→half-open", now))
		return true
	case HalfOpen:
		if b.halfInFlt >= 1 { // 半开一次只放一个，不放全量
			return false
		}
		b.halfInFlt++
		return true
	}
	return true
}

// Record 上报一次真实调用的结果。ok=false 代表超时 / 5xx / 连接失败。
func (b *Breaker) Record(now int64, ok bool) {
	b.roll(now)
	bk := &b.buckets[(now/100)%10]
	bk.total++
	if !ok {
		bk.fail++
	}
	switch b.state {
	case HalfOpen:
		if b.halfInFlt > 0 {
			b.halfInFlt--
		}
		if !ok {
			b.trip(now)
			return
		}
		b.halfOK++
		if b.halfOK >= b.halfOpenMax {
			b.state = Closed
			b.buckets = [10]bucket{} // 闭合清空旧窗口，避免刚闭合又被历史失败打开
			b.transitions = append(b.transitions, fmt.Sprintf(
				"%5dms half-open→closed（连续 %d 次成功）", now, b.halfOpenMax))
		}
	case Closed:
		t, f := b.stats()
		if t >= b.minRequests && float64(f)/float64(t) >= b.failRate {
			b.trip(now)
		}
	}
}

func (b *Breaker) trip(now int64) {
	b.state = Open
	b.openedAt = now
	b.halfInFlt, b.halfOK = 0, 0
	b.transitions = append(b.transitions, fmt.Sprintf("%5dms →open", now))
}

type result struct {
	forwarded, rejected, downstreamFail int
	faultFwd, faultRej                  int // 故障窗口 2s–6s 内的放行 / 拒绝
	p50, p99                            int
	transitions                         []string
}

// simulate 跑 10s：200 QPS（每 5ms 一个请求），下游在 2s–6s 全挂。
// 正常 RT 8ms，故障时 300ms 超时。
func simulate(withBreaker bool, withCSV bool) result {
	var br *Breaker
	if withBreaker {
		br = NewBreaker(20, 0.5, 1000, 3)
	}
	var r result
	var lat []int
	var fwd, rej, fail [100]int // 每 100ms 一个格子

	for t := int64(0); t < 10000; t += 5 {
		broken := t >= 2000 && t < 6000
		allowed := true
		if withBreaker {
			allowed = br.Allow(t)
		}
		if !allowed {
			r.rejected++
			lat = append(lat, 0)
			if broken {
				r.faultRej++
			}
			if withCSV {
				rej[t/100]++
			}
			continue
		}
		r.forwarded++
		if broken {
			r.faultFwd++
			r.downstreamFail++
			lat = append(lat, 300)
		} else {
			lat = append(lat, 8)
		}
		if withBreaker {
			br.Record(t, !broken)
		}
		if withCSV {
			fwd[t/100]++
			if broken {
				fail[t/100]++
			}
		}
	}
	sort.Ints(lat)
	r.p50, r.p99 = lat[len(lat)/2], lat[len(lat)*99/100]
	if withBreaker {
		r.transitions = br.transitions
	}
	if withCSV {
		w := csv.NewWriter(os.Stdout)
		_ = w.Write([]string{"t_ms", "forwarded", "rejected", "downstream_fail", "down"})
		for i := 0; i < 100; i++ {
			down := 0
			if i >= 20 && i < 60 {
				down = 1
			}
			_ = w.Write([]string{fmt.Sprint(i * 100), fmt.Sprint(fwd[i]), fmt.Sprint(rej[i]), fmt.Sprint(fail[i]), fmt.Sprint(down)})
		}
		w.Flush()
	}
	return r
}

// ---------- ② 低流量接口 ----------

type lowResult struct {
	opened   bool
	probes   int // 半开态被当成探测放行的请求数
	rejected int
	trips    []string
}

// lowTraffic 模拟 1 QPS（每秒 1 个请求），只有 t=2000ms 那一次偶发超时，
// 其余全部成功。观察一次抖动会不会打开熔断、打开后拒绝几个用户。
func lowTraffic(minReq int) lowResult {
	br := NewBreaker(minReq, 0.5, 1000, 3)
	var r lowResult
	for t := int64(0); t < 10000; t += 1000 {
		if !br.Allow(t) {
			r.rejected++
			continue
		}
		if br.state == HalfOpen {
			r.probes++
		}
		br.Record(t, t != 2000)
	}
	r.opened = len(br.transitions) > 0
	r.trips = br.transitions
	return r
}

// ---------- ③ 降级 ----------

type Resp struct {
	Items    []string
	Degraded bool
	Reason   string
}

// getRecs 是推荐接口的降级链：主调用 → 旧缓存 → 默认值。
// 关键不是“不报错”，而是返回的响应必须告诉调用方：这是降级结果。
func getRecs(primary func() ([]string, error), cache func() []string) Resp {
	items, err := primary()
	if err == nil {
		return Resp{Items: items}
	}
	if old := cache(); len(old) > 0 {
		return Resp{Items: old, Degraded: true, Reason: "stale-cache"}
	}
	return Resp{Items: defaultRecs, Degraded: true, Reason: "default"}
}

var defaultRecs = []string{"热销榜"}

func degradeDemo() {
	ok := func() ([]string, error) { return []string{"耳机", "键盘", "显示器"}, nil }
	timeout := func() ([]string, error) { return nil, fmt.Errorf("timeout: 3s") }
	hasCache := func() []string { return []string{"耳机", "键盘"} }
	noCache := func() []string { return nil }

	show := func(name string, r Resp) {
		fmt.Printf("%-22s items=%-18s degraded=%-5v reason=%q\n", name, strings.Join(r.Items, ","), r.Degraded, r.Reason)
	}
	show("正常", getRecs(ok, hasCache))
	show("下游超时+有旧缓存", getRecs(timeout, hasCache))
	show("下游超时+没有缓存", getRecs(timeout, noCache))
}

// ---------- ④ 概率熔断公式 ----------

// sreDrop 逐行复刻 onexmesh pkg/resilience/breaker.go 的 accept()：
// 不跑真实请求，只把一组窗口统计值代进公式，验证“成功均匀分布时预热因子为 0”。
func sreDrop(success, failure, failingBuckets, workingBuckets int) (w, drop float64) {
	const (
		k          = 1.5
		minK       = 1.1
		protection = 5
		buckets    = 40
	)
	total := success + failure
	w = k - (k-minK)*float64(failingBuckets)/buckets
	atLeastW := w
	if atLeastW < minK {
		atLeastW = minK
	}
	weighted := atLeastW * float64(success)
	drop = (float64(total-protection) - weighted) / float64(total+1)
	if drop <= 0 {
		return w, 0
	}
	drop *= float64(buckets-workingBuckets) / buckets
	return w, drop
}

func main() {
	csvMode := flag.Bool("csv", false, "只输出 200 QPS 仿真的 100ms 分桶 CSV（给 assets/35.6/make-figures.py 用）")
	flag.Parse()

	if *csvMode {
		simulate(true, true)
		return
	}

	no := simulate(false, false)
	yes := simulate(true, false)

	fmt.Println("=== ① 200 QPS，下游 2s–6s 全挂（窗口 1s / 阈值 50% / 最小 20 / 打开 1s） ===")
	fmt.Printf("%-8s %8s %10s %10s %8s %8s\n", "方案", "放行", "快速失败", "下游失败", "P50", "P99")
	fmt.Printf("%-8s %8d %10d %10d %7dms %7dms\n", "无熔断", no.forwarded, no.rejected, no.downstreamFail, no.p50, no.p99)
	fmt.Printf("%-8s %8d %10d %10d %7dms %7dms\n", "有熔断", yes.forwarded, yes.rejected, yes.downstreamFail, yes.p50, yes.p99)
	fmt.Println("\n状态迁移：")
	for _, s := range yes.transitions {
		fmt.Println("   ", s)
	}
	fmt.Printf("\n故障 4s 内打到下游的请求：无熔断 %d 次，有熔断 %d 次（约 %.1f 倍），快速失败 %d 次\n",
		no.faultFwd, yes.faultFwd, float64(no.faultFwd)/float64(yes.faultFwd), yes.faultRej)

	fmt.Println("\n=== ② 1 QPS，t=2s 只有一次偶发超时 ===")
	for _, mr := range []int{0, 20} {
		r := lowTraffic(mr)
		fmt.Printf("minRequests=%-2d 打开=%-5v 探测=%d 拒绝=%d", mr, r.opened, r.probes, r.rejected)
		if len(r.trips) > 0 {
			fmt.Printf("  迁移：%v", r.trips)
		}
		fmt.Println()
	}

	fmt.Println("\n=== ③ 降级：推荐服务超时后返回什么 ===")
	degradeDemo()

	fmt.Println("\n=== ④ SRE 概率熔断公式：三组窗口代入 ===")
	fmt.Printf("%-18s %-12s %-10s %8s %10s\n", "成功/失败", "失败桶", "有成功桶", "w", "丢弃比例")
	for _, c := range []struct {
		name             string
		ok, fail, fb, wb int
	}{
		{"95 / 5", 95, 5, 5, 40},
		{"40 / 40（均匀）", 40, 40, 40, 40},
		{"0 / 100", 0, 100, 40, 0},
	} {
		w, drop := sreDrop(c.ok, c.fail, c.fb, c.wb)
		fmt.Printf("%-18s %-12d %-10d %8.2f %9.1f%%\n", c.name, c.fb, c.wb, w, drop*100)
	}
}
