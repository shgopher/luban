package main

import (
	"fmt"
	"sort"
)

// Order 是一条订单事件。同一笔订单会以多个版本（version）出现：
// 先 paid v1，退款后变成 refunded v2；重复投递则是同一个版本再来一遍。
type Order struct {
	ID        string
	User      string
	Amount    int
	Status    string
	EventTime int // 事情真正发生的时刻（秒）
	Arrive    int // 流程序收到它的时刻（秒）
	Version   int
}

// Window 是一个「1 分钟事件时间窗口 × 区域」的聚合结果。
type Window struct {
	Start, End         int
	Region             string
	Gross, Refund, Net int
	Version            int
	First, Last        int
	Closed             int
}

// 用户到区域的映射就是最小的「维表」：u1/u2 在 east，u3/u4 在 west。
var regionOf = map[string]string{"u1": "east", "u2": "east", "u3": "west", "u4": "west"}

// 到达顺序：o1 的重复投递在 100s；o2 的退款在 150s 才到，但事件时间仍是 15s。
var events = []Order{
	{"o1", "u1", 100, "paid", 10, 12, 1},
	{"o2", "u3", 200, "paid", 15, 16, 1},
	{"o3", "u2", 50, "paid", 65, 70, 1},
	{"o4", "u4", 300, "paid", 80, 82, 1},
	{"o1", "u1", 100, "paid", 10, 100, 1}, // 重复投递：同一版本
	{"o5", "u1", 120, "paid", 130, 132, 1},
	{"o2", "u3", 200, "refunded", 15, 150, 2}, // 迟到退款：版本更高
	{"o6", "u3", 80, "paid", 190, 195, 1},
	{"o7", "u2", 70, "paid", 250, 252, 1},
}

const watermarkDelay = 30

type Pipeline struct {
	orders     map[string]Order   // 每个订单只留最新版本（DWD 去重后的结果）
	olap       map[string]*Window // 主键 = 窗口起点 + 区域，模拟 OLAP 表的主键 upsert
	appendRows []Window           // 反例：只追加不覆盖时，每次重算都留一行
	maxET      int
	dupSkipped int
}

func key(start int, region string) string { return fmt.Sprintf("%02d|%s", start, region) }

// accept 是入口：先去重，再重算受影响窗口，最后按水位关闭已经「等够了」的窗口。
func (p *Pipeline) accept(o Order) bool {
	old, ok := p.orders[o.ID]
	if ok && o.Version <= old.Version {
		p.dupSkipped++ // 旧版本或同版本=重复投递，直接跳过
		return false
	}
	p.orders[o.ID] = o
	p.recompute(o)
	if o.EventTime > p.maxET {
		p.maxET = o.EventTime
	}
	p.closeWindows(o.Arrive)
	return true
}

// recompute 只重算这条事件所属的 (窗口, 区域)：从订单表里重新求和，再覆盖 OLAP 里的那一行。
func (p *Pipeline) recompute(o Order) {
	start := o.EventTime / 60 * 60
	region := regionOf[o.User]
	var gross, refund int
	for _, x := range p.orders {
		if x.EventTime/60*60 != start || regionOf[x.User] != region {
			continue
		}
		gross += x.Amount
		if x.Status == "refunded" {
			refund += x.Amount
		}
	}
	k := key(start, region)
	w, ok := p.olap[k]
	if !ok {
		w = &Window{Start: start, End: start + 60, Region: region, First: o.Arrive}
		p.olap[k] = w
	}
	w.Gross, w.Refund, w.Net = gross, refund, gross-refund
	w.Version++
	w.Last = o.Arrive
	cp := *w
	p.appendRows = append(p.appendRows, cp) // append-only 反例：旧版本不会被覆盖
}

// closeWindows：水位 = 见过的最大事件时间 - 30s；窗口右边界 <= 水位的，标记为已关闭。
func (p *Pipeline) closeWindows(now int) {
	wm := p.maxET - watermarkDelay
	for _, w := range p.olap {
		if w.Closed == 0 && w.End <= wm {
			w.Closed = now
		}
	}
}

// flush 在流结束时把还没关闭的窗口按最终水位刷出。
func (p *Pipeline) flush(at int) {
	for _, w := range p.olap {
		if w.Closed == 0 {
			w.Closed = at
		}
	}
}

func (p *Pipeline) dump(title string) {
	fmt.Printf("\n=== %s ===\n", title)
	fmt.Printf("%-10s %-7s %-7s %-7s %-7s %-5s %-6s %-6s %-6s\n",
		"window", "region", "gross", "refund", "net", "ver", "first", "last", "closed")
	ws := make([]*Window, 0, len(p.olap))
	for _, w := range p.olap {
		ws = append(ws, w)
	}
	sort.Slice(ws, func(i, j int) bool {
		if ws[i].Start != ws[j].Start {
			return ws[i].Start < ws[j].Start
		}
		return ws[i].Region < ws[j].Region
	})
	for _, w := range ws {
		fmt.Printf("[%02d,%02d)    %-7s %-7d %-7d %-7d %-6d %-5d %-6d %-6d\n",
			w.Start, w.End, w.Region, w.Gross, w.Refund, w.Net, w.Version, w.First, w.Last, w.Closed)
	}
}

// batch 模拟离线重算：从「按业务主键去重后的订单」直接 group by 窗口 + 区域。
func (p *Pipeline) batch() map[string][3]int {
	m := map[string][3]int{}
	for _, o := range p.orders {
		k := key(o.EventTime/60*60, regionOf[o.User])
		v := m[k]
		v[0] += o.Amount
		if o.Status == "refunded" {
			v[1] += o.Amount
		}
		v[2] = v[0] - v[1]
		m[k] = v
	}
	return m
}

func main() {
	p := &Pipeline{orders: map[string]Order{}, olap: map[string]*Window{}}

	for _, o := range events[:6] { // 到 o5 为止
		p.accept(o)
	}
	p.dump("迟到退款前（o5 刚写入，[0,60) 已按水位关闭）")

	p.accept(events[6]) // o2 退款
	p.dump("迟到退款后（o2 从 paid 改为 refunded，upsert 覆盖旧版本）")

	for _, o := range events[7:] {
		p.accept(o)
	}
	p.flush(252)
	p.dump("最终结果（与批处理重算对比）")

	batch := p.batch()
	diff := 0
	for k, v := range batch {
		w := p.olap[k]
		if w == nil || w.Gross != v[0] || w.Refund != v[1] || w.Net != v[2] {
			diff++
		}
	}
	gross, net := 0, 0
	for _, w := range p.olap {
		gross += w.Gross
		net += w.Net
	}
	fmt.Printf("\n批处理重算：%d 个窗口，与实时 OLAP 差异 %d 个；实时总 gross=%d net=%d\n", len(batch), diff, gross, net)

	ag, an := 0, 0
	for _, w := range p.appendRows {
		ag += w.Gross
		an += w.Net
	}
	fmt.Printf("append-only 反例：写入 %d 行，按行求和 gross=%d net=%d（重复计算旧版本）\n",
		len(p.appendRows), ag, an)
	fmt.Printf("去重：跳过 %d 条重复投递；若不跳过，gross 还会多 100\n", p.dupSkipped)
	fmt.Println("迟到修正：o2 的事件时间是 15s，但直到 150s 才到；[0,60) west 的版本从 v1 升到 v2。")
}
