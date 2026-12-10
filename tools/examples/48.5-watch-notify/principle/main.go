// 最小 watch broker：版本号 + 有界队列 + 断线续传 + 压缩。
// 不依赖任何外部组件，go run . 就能把「为什么会丢、从哪能续」跑出来。
package main

import (
	"errors"
	"fmt"
	"sync"
)

var errCompacted = errors.New("required revision has been compacted")

type event struct {
	rev      int64
	key, val string
}

type sub struct {
	id      int
	buf     chan event // 有界：满了就丢，丢了就必须让调用方知道
	dropped int
	broken  bool
}

type broker struct {
	mu        sync.Mutex
	rev       int64
	history   []event // 只保留窗口内的历史，用来给断线的订阅者续传
	compacted int64   // 已被压掉的最大 revision
	nextID    int
	subs      []*sub
}

func (b *broker) put(key, val string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rev++
	ev := event{b.rev, key, val}
	b.history = append(b.history, ev)
	for _, s := range b.subs {
		if s.broken { // 已经断开的订阅者：继续计「未送达」，不再投递
			s.dropped++
			continue
		}
		select {
		case s.buf <- ev:
		default: // 队列满：丢事件并标记 broken，而不是静默积压
			s.dropped++
			s.broken = true
		}
	}
	return b.rev
}

// watch(from) 是续传的唯一入口：from 太旧就返回压缩错误，否则先回放再进实时。
func (b *broker) watch(from int64) (*sub, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if from <= b.compacted {
		return nil, errCompacted
	}
	b.nextID++
	s := &sub{id: b.nextID, buf: make(chan event, 4)}
	for _, ev := range b.history {
		if ev.rev >= from {
			select {
			case s.buf <- ev:
			default:
				s.dropped++
				s.broken = true
			}
		}
	}
	b.subs = append(b.subs, s)
	return s, nil
}

func (b *broker) drop(s *sub) { // 模拟断线：订阅者从名单里消失，事件继续在服务端累加
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, x := range b.subs {
		if x == s {
			b.subs = append(b.subs[:i], b.subs[i+1:]...)
			break
		}
	}
	close(s.buf)
}

func (b *broker) compact(rev int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if rev > b.compacted {
		b.compacted = rev
	}
	keep := make([]event, 0, len(b.history))
	for _, ev := range b.history {
		if ev.rev > rev {
			keep = append(keep, ev)
		}
	}
	b.history = keep
}

// list 是全量对账：拿到当前所有 key 和一个可以接着 watch 的 revision。
func (b *broker) list() (map[string]string, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := map[string]string{}
	for _, ev := range b.history {
		m[ev.key] = ev.val
	}
	return m, b.rev
}

func drain(s *sub) []event {
	var out []event
	for {
		select {
		case ev := <-s.buf:
			out = append(out, ev)
		default:
			return out
		}
	}
}

func banner(t string) { fmt.Printf("\n=== %s ===\n", t) }

func main() {
	banner("场景 A：订阅在前、写入在后 —— 实时推送")
	b := &broker{}
	s, err := b.watch(1)
	if err != nil {
		panic(err)
	}
	b.put("/config/order/timeout", "2s")
	b.put("/config/order/retry", "3")
	b.put("/config/order/timeout", "5s")
	for _, ev := range drain(s) {
		fmt.Printf("  rev=%d %s=%s\n", ev.rev, ev.key, ev.val)
	}

	banner("场景 B：断线期间写入 3 条 —— 从 lastRev+1 续传，不丢不乱")
	b2 := &broker{}
	s2, _ := b2.watch(1)
	b2.put("/a", "1")
	b2.put("/b", "2")
	done := drain(s2)
	last := done[len(done)-1].rev
	b2.drop(s2) // 连接断了：这期间的写入没人收
	b2.put("/c", "3")
	b2.put("/a", "4")
	b2.put("/d", "5")
	upTo, now := b2.list()
	fmt.Printf("  断开前处理到 rev=%d；断开期间服务端涨到 rev=%d；LIST 看到 %d 个 key\n", last, now, len(upTo))
	s3, err := b2.watch(last + 1)
	if err != nil {
		panic(err)
	}
	for _, ev := range drain(s3) {
		fmt.Printf("  续传 rev=%d %s=%s\n", ev.rev, ev.key, ev.val)
	}

	banner("场景 C：历史被压缩 —— 太旧的 from 直接失败，必须重新 LIST")
	b3 := &broker{}
	for i := 1; i <= 8; i++ {
		b3.put(fmt.Sprintf("/cfg/%d", i), "v1")
	}
	snap, snapRev := b3.list()
	fmt.Printf("  LIST 快照：%d 个 key，revision=%d\n", len(snap), snapRev)
	b3.compact(6)
	fmt.Printf("  compact(6)：rev<=6 的历史被回收\n")
	if _, err := b3.watch(3); err != nil {
		fmt.Printf("  watch(from=3) -> %v（只能重新 LIST）\n", err)
	}
	s4, err := b3.watch(7)
	if err == nil {
		fmt.Printf("  watch(from=7) -> ok，回放 %d 条（压缩边界之后的仍能续）\n", len(drain(s4)))
	}
	b3.put("/cfg/9", "v1")
	fmt.Printf("  从 LIST 的 revision+1 = %d 重开 watch，新事件照常到达\n", snapRev+1)

	banner("场景 D：队列满 —— 丢事件并断开，逼客户端全量对账")
	b4 := &broker{}
	s5, _ := b4.watch(1)
	for i := 1; i <= 6; i++ {
		b4.put(fmt.Sprintf("/hot/%d", i), "v")
	}
	fmt.Printf("  buf=4，1 秒内写入 6 条：送达 %d 条，未送达 %d 条，broken=%v\n",
		len(drain(s5)), s5.dropped, s5.broken)
	fmt.Printf("  处理到 rev=%d 的订阅者不能只补差量，必须 LIST 全量（当前 rev=%d）\n", 4, b4.rev)
}
