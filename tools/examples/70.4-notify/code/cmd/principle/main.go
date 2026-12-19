package main

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Event struct {
	ID     string
	To     string
	From   string
	Type   string // like / comment / follow
	Object string
	At     time.Time
}

type Agg struct {
	Key        string
	Recipient  string
	Type       string
	Object     string
	Actors     map[string]int
	EventCount int
	Title      string
	WindowEnd  time.Time
	DeliverAt  time.Time
	Delivered  bool
	InboxID    int
}

type InboxItem struct {
	ID     int
	To     string
	Title  string
	Read   bool
	AggKey string
}

type Hub struct {
	mu      sync.Mutex
	seen    map[string]bool
	aggs    map[string]*Agg
	order   []string
	inbox   []*InboxItem
	unread  map[string]int
	pushes  int
	pushLog []string
	window  time.Duration
}

func NewHub() *Hub {
	return &Hub{seen: map[string]bool{}, aggs: map[string]*Agg{}, unread: map[string]int{}, window: 10 * time.Minute}
}

func quietEnd(t time.Time) time.Time {
	// 静默时段 23:00 - 次日 08:00：落在时段内的事件合并到次日 08:00 送达
	if t.Hour() >= 23 {
		n := t.AddDate(0, 0, 1)
		return time.Date(n.Year(), n.Month(), n.Day(), 8, 0, 0, 0, t.Location())
	}
	if t.Hour() < 8 {
		return time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, t.Location())
	}
	return time.Time{}
}

func (h *Hub) Ingest(ev Event) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen[ev.ID] {
		return "duplicate"
	}
	h.seen[ev.ID] = true
	ws := ev.At.Truncate(h.window)
	we := ws.Add(h.window)
	deliverAt := we
	if q := quietEnd(ev.At); !q.IsZero() && q.After(deliverAt) {
		deliverAt = q
	}
	key := fmt.Sprintf("%s|%s|%s|%s", ev.To, ev.Type, ev.Object, ws.Format("15:04"))
	a, ok := h.aggs[key]
	if !ok {
		a = &Agg{Key: key, Recipient: ev.To, Type: ev.Type, Object: ev.Object, Actors: map[string]int{}, WindowEnd: we, DeliverAt: deliverAt}
		h.aggs[key] = a
		h.order = append(h.order, key)
	}
	a.Actors[ev.From]++
	a.EventCount++
	if deliverAt.After(a.DeliverAt) {
		a.DeliverAt = deliverAt
	}
	a.Title = renderTitle(a)
	return "accepted"
}

func renderTitle(a *Agg) string {
	actors := make([]string, 0, len(a.Actors))
	for k := range a.Actors {
		actors = append(actors, k)
	}
	sort.Strings(actors)
	switch a.Type {
	case "like":
		switch len(actors) {
		case 1:
			return fmt.Sprintf("%s 赞了你的帖子", actors[0])
		case 2:
			return fmt.Sprintf("%s 和 %s 赞了你的帖子", actors[0], actors[1])
		default:
			return fmt.Sprintf("%s 等 %d 人赞了你的帖子", actors[0], len(actors))
		}
	case "comment":
		if a.EventCount > 1 {
			return fmt.Sprintf("%s 评论了你的帖子（%d 条）", actors[0], a.EventCount)
		}
		return fmt.Sprintf("%s 评论了你的帖子", actors[0])
	default:
		return fmt.Sprintf("%s 关注了你", actors[0])
	}
}

// 送达：条件检查 Delivered，多个 worker 并发也只有一个写 inbox / push
func (h *Hub) DeliverDue(now time.Time, workers int) int {
	var wg sync.WaitGroup
	delivered := 0
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			h.mu.Lock()
			var due []*Agg
			for _, k := range h.order {
				a := h.aggs[k]
				if !a.Delivered && !a.DeliverAt.After(now) {
					due = append(due, a)
				}
			}
			h.mu.Unlock()
			for _, a := range due {
				h.mu.Lock()
				if !a.Delivered && !a.DeliverAt.After(now) {
					a.Delivered = true
					h.pushes++
					h.pushLog = append(h.pushLog, fmt.Sprintf("push to=%s title=%q", a.Recipient, a.Title))
					h.inbox = append(h.inbox, &InboxItem{ID: len(h.inbox) + 1, To: a.Recipient, Title: a.Title, AggKey: a.Key})
					h.unread[a.Recipient]++
					delivered += 1
				}
				h.mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	return delivered
}

func (h *Hub) ListInbox(to string) []*InboxItem {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []*InboxItem
	for _, it := range h.inbox {
		if it.To == to {
			out = append(out, it)
		}
	}
	return out
}

func (h *Hub) MarkRead(id int, to string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, it := range h.inbox {
		if it.ID == id && it.To == to && !it.Read {
			it.Read = true
			if h.unread[to] > 0 {
				h.unread[to]--
			}
			return 1
		}
	}
	return 0
}

func main() {
	h := NewHub()
	base := time.Date(2026, 12, 19, 10, 5, 0, 0, time.Local)
	// 5 条点赞事件：u1 连赞 3 次，u2、u3 各 1 次
	evs := []Event{
		{"e1", "u0", "u1", "like", "post100", base},
		{"e2", "u0", "u1", "like", "post100", base.Add(10 * time.Second)},
		{"e3", "u0", "u1", "like", "post100", base.Add(20 * time.Second)},
		{"e4", "u0", "u2", "like", "post100", base.Add(30 * time.Second)},
		{"e5", "u0", "u3", "like", "post100", base.Add(40 * time.Second)},
		// u4 连评 3 条，u5 关注
		{"e6", "u0", "u4", "comment", "post100", base.Add(50 * time.Second)},
		{"e7", "u0", "u4", "comment", "post100", base.Add(60 * time.Second)},
		{"e8", "u0", "u4", "comment", "post100", base.Add(70 * time.Second)},
		{"e9", "u0", "u5", "follow", "u0", base.Add(80 * time.Second)},
	}
	accepted, dup := 0, 0
	for _, e := range evs {
		if h.Ingest(e) == "accepted" {
			accepted++
		}
	}
	// 重放 e3，应被 event_id 去重
	if h.Ingest(evs[2]) == "duplicate" {
		dup++
	}
	fmt.Printf("9 条原始事件 + 1 条重放：接受=%d 去重=%d 聚合数=%d\n", accepted, dup, len(h.aggs))
	for _, k := range h.order {
		a := h.aggs[k]
		fmt.Printf("聚合 key=%s events=%d actors=%d title=%q\n", k, a.EventCount, len(a.Actors), a.Title)
	}
	before := h.DeliverDue(base.Add(4*time.Minute), 10)
	at := h.DeliverDue(base.Add(5*time.Minute), 10)
	fmt.Printf("窗口结束前送达=%d 到点 10 并发送达=%d 推送次数=%d 收件箱=%d 未读=%d\n",
		before, at, h.pushes, len(h.inbox), h.unread["u0"])
	items := h.ListInbox("u0")
	for _, it := range items {
		fmt.Printf("inbox#%d %s\n", it.ID, it.Title)
	}
	r1 := h.MarkRead(1, "u0")
	r2 := h.MarkRead(1, "u0")
	fmt.Printf("标记已读：第一次 affected=%d 第二次 affected=%d 未读=%d\n", r1, r2, h.unread["u0"])

	// 静默时段：23:30 的关注合并到次日 08:00
	night := time.Date(2026, 12, 19, 23, 30, 0, 0, time.Local)
	h.Ingest(Event{"e10", "u0", "u6", "follow", "u0", night})
	fmt.Printf("静默事件 deliverAt=%s\n", h.aggs[fmt.Sprintf("u0|follow|u0|23:30")].DeliverAt.Format("2006-01-02 15:04"))
	quietBefore := h.DeliverDue(night.Add(11*time.Minute), 10)
	quietAfter := h.DeliverDue(time.Date(2026, 12, 20, 8, 0, 0, 0, time.Local), 10)
	fmt.Printf("23:41 送达=%d 次日 08:00 送达=%d 未读=%d 推送总次数=%d\n", quietBefore, quietAfter, h.unread["u0"], h.pushes)
}
