// 原理版：本地优先的待发队列（outbox）—— 幂等键、按聚合有序、重启恢复、服务端去重。
// 只用 Go 标准库：go run ./principle
// 它不装 SQLite，也不发网络：队列存在一个 JSONL 文件里，网络用一个假服务端函数代替。
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

type Event struct {
	Seq    int    `json:"seq"`
	Key    string `json:"key"`
	Agg    string `json:"agg"`
	Action string `json:"action"`
	Status string `json:"status"` // pending / sent
	Tries  int    `json:"tries"`
}

const queueFile = "/tmp/luban-732-outbox.jsonl"

// 用户点了 4 下：post-7 两次（点赞、评论），post-8 两次（点赞、关注）。
var seed = []Event{
	{Seq: 1, Key: "dev1-01", Agg: "post-7", Action: "like", Status: "pending"},
	{Seq: 2, Key: "dev1-02", Agg: "post-8", Action: "like", Status: "pending"},
	{Seq: 3, Key: "dev1-03", Agg: "post-7", Action: "comment", Status: "pending"},
	{Seq: 4, Key: "dev1-04", Agg: "post-8", Action: "follow", Status: "pending"},
}

// fakeServer 按幂等键去重：同一个 key 第二次到达只回 duplicate，不再改账。
type fakeServer struct {
	seen    map[string]bool
	applied int
	byAgg   map[string]int
	dup     int
}

func (s *fakeServer) handle(e Event) string {
	if e.Key == "dev1-01" && e.Tries == 1 {
		return "500" // 第一次发，服务端故障
	}
	if s.seen[e.Key] {
		s.dup++
		return "duplicate"
	}
	s.seen[e.Key] = true
	s.applied++
	s.byAgg[e.Agg]++
	return "200"
}

func load() []Event {
	var q []Event
	f, err := os.Open(queueFile)
	if err != nil {
		return q
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Event
		_ = json.Unmarshal(sc.Bytes(), &e)
		q = append(q, e)
	}
	return q
}

func save(q []Event) {
	f, _ := os.Create(queueFile)
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, e := range q {
		b, _ := json.Marshal(e)
		w.Write(b)
		w.WriteByte('\n')
	}
	_ = w.Flush()
}

// blocked：同一个聚合里还有更小的 seq 没发出去，就必须等它 —— 只保证聚合内有序。
func blocked(q []Event, e Event) bool {
	for _, x := range q {
		if x.Status == "pending" && x.Agg == e.Agg && x.Seq < e.Seq {
			return true
		}
	}
	return false
}

func flush(q []Event, s *fakeServer, round int) {
	for i := range q {
		e := &q[i]
		if e.Status != "pending" {
			continue
		}
		if blocked(q, *e) {
			fmt.Printf("轮次 %d：seq%d %s -> 阻塞（同聚合的更早事件还没完成）\n", round, e.Seq, e.Agg)
			continue
		}
		e.Tries++
		r := s.handle(*e)
		if r == "200" {
			e.Status = "sent"
		}
		fmt.Printf("轮次 %d：seq%d %s(%s) -> %s，status=%s tries=%d\n", round, e.Seq, e.Agg, e.Action, r, e.Status, e.Tries)
		save(q)
	}
}

func count(q []Event, status string) int {
	n := 0
	for _, e := range q {
		if e.Status == status {
			n++
		}
	}
	return n
}

func main() {
	os.Remove(queueFile) // 为了可重跑从空队列开始；真实 App 当然不会删自己的队列
	q := append([]Event{}, seed...)
	save(q)
	fmt.Printf("首次启动：入队 %d 条（seq 1..4），先落盘，UI 立即成功\n", len(q))
	s := &fakeServer{seen: map[string]bool{}, byAgg: map[string]int{}}
	flush(q, s, 1)
	fmt.Printf("—— 模拟杀进程：清空内存，重新从磁盘加载（pending=%d sent=%d）——\n", count(q, "pending"), count(q, "sent"))
	q = load() // 重启：内存里的队列没了，只剩磁盘上的
	flush(q, s, 2)
	// 网络抖动：确认包丢了，客户端拿同一个 key 重发一次 seq2，服务端应当去重
	for i := range q {
		if q[i].Seq == 2 {
			r := s.handle(q[i])
			fmt.Printf("重发：seq2 用同一 key %s -> %s（服务端 applied 仍是 %d）\n", q[i].Key, r, s.applied)
		}
	}
	fmt.Printf("最终：pending=%d sent=%d；服务端 applied=%d（post-7=%d post-8=%d），duplicates=%d\n",
		count(q, "pending"), count(q, "sent"), s.applied, s.byAgg["post-7"], s.byAgg["post-8"], s.dup)
}