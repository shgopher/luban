package main

// 平台侧推送 + 商家侧验签，两个角色跑在同一台机器上，中间是真 HTTP。
// 平台：签名、投递、指数退避重试、进死信、手动重放。
// 商家：验签、时间窗、事件去重、故意失败一次用来触发重试。

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	secret     = "whsec_demo_2f9c"
	merchant   = "127.0.0.1:8083"
	dlqPath    = "dlq.jsonl"
	windowSecs = 300
)

func sign(ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// ---------- 商家侧 ----------

type mstate struct {
	mu        sync.Mutex
	seen      map[string]bool // 事件 ID 去重
	executed  int             // 真正执行业务的次数
	failTimes int             // 接下来还要故意失败几次（用来触发平台重试）
	received  int
}

func (m *mstate) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	ts := r.Header.Get("X-Timestamp")
	sig := r.Header.Get("X-Signature")
	eid := r.Header.Get("X-Event-Id")

	m.mu.Lock()
	defer m.mu.Unlock()
	m.received++

	t, err := time.Parse(time.RFC3339, ts)
	if err != nil || time.Since(t).Abs() > windowSecs*time.Second {
		w.WriteHeader(401)
		fmt.Fprintf(w, "timestamp skew 超出 ±%d 秒\n", windowSecs)
		return
	}
	if !hmac.Equal([]byte(sig), []byte(sign(ts, body))) {
		w.WriteHeader(401)
		fmt.Fprint(w, "signature mismatch\n")
		return
	}
	if m.failTimes > 0 { // 写在验签之后：只有“真事件”才会进入业务失败分支
		m.failTimes--
		w.WriteHeader(500)
		fmt.Fprint(w, "db busy\n")
		return
	}
	if m.seen[eid] {
		fmt.Fprint(w, "duplicate, skipped\n")
		return
	}
	m.seen[eid] = true
	m.executed++
	fmt.Fprint(w, "ok\n")
}

func (m *mstate) stats(w http.ResponseWriter, _ *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fmt.Fprintf(w, "received=%d executed=%d\n", m.received, m.executed)
}

// ---------- 平台侧 ----------

type event struct {
	ID     string `json:"event_id"`
	Type   string `json:"type"`
	Amount int    `json:"amount"`
}

type attempt struct {
	N      int
	Status int
	Body   string
	Wait   time.Duration
}

type outcome struct {
	Delivered bool
	Attempts  []attempt
}

// deliver 投递一条事件：2xx 停止；5xx 退避重试；4xx 说明对方明确拒绝，重试无意义，直接进死信。
// 真实排期是 1/5/30/120/600 秒，这里压到毫秒级，只为让一次运行能看完全部台阶。
func deliver(evt event, delays []time.Duration) outcome {
	body, _ := json.Marshal(evt)
	var out outcome
	for i, d := range delays {
		ts := time.Now().UTC().Format(time.RFC3339)
		req, _ := http.NewRequest("POST", "http://"+merchant+"/webhook", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Event-Id", evt.ID)
		req.Header.Set("X-Timestamp", ts)
		req.Header.Set("X-Signature", sign(ts, body))

		resp, err := http.DefaultClient.Do(req)
		a := attempt{N: i + 1}
		if err != nil {
			a.Status, a.Body = 0, err.Error()
		} else {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			a.Status, a.Body = resp.StatusCode, strings.TrimSpace(string(b))
		}
		out.Attempts = append(out.Attempts, a)

		if a.Status >= 200 && a.Status < 300 {
			out.Delivered = true
			return out
		}
		if a.Status >= 400 && a.Status < 500 {
			return out // 4xx 不重试
		}
		if i < len(delays)-1 {
			out.Attempts[len(out.Attempts)-1].Wait = d // 只有真的会再试一次时，才把“等多久”填上
			time.Sleep(d)
		}
	}
	return out
}

func appendDLQ(evt event, reason string) {
	f, _ := os.OpenFile(dlqPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	defer f.Close()
	rec, _ := json.Marshal(map[string]any{
		"event": evt, "reason": reason,
		"dead_at": time.Now().UTC().Format(time.RFC3339),
	})
	fmt.Fprintln(f, string(rec))
}

func readDLQ() []event {
	f, err := os.Open(dlqPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	var evts []event
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var rec struct {
			Event event `json:"event"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) == nil {
			evts = append(evts, rec.Event)
		}
	}
	return evts
}

func printAttempts(o outcome) {
	for _, a := range o.Attempts {
		wait := ""
		if a.Wait > 0 {
			wait = fmt.Sprintf("，%v 后重试", a.Wait)
		}
		fmt.Printf("   第 %d 次 -> %d %s%s\n", a.N, a.Status, a.Body, wait)
	}
}

func main() {
	os.Remove(dlqPath)
	m := &mstate{seen: map[string]bool{}}
	go func() {
		srv := &http.Server{Addr: merchant}
		http.HandleFunc("/webhook", m.handler)
		http.HandleFunc("/stats", m.stats)
		http.ListenAndServe(srv.Addr, nil)
	}()
	for i := 0; i < 50; i++ {
		if c, err := net.Dial("tcp", merchant); err == nil {
			c.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	fmt.Printf("商家侧已就绪：http://%s/webhook（签名密钥 %s：%d 字节）\n", merchant, "whsec_…", len(secret))

	delays := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond}
	send := func(desc string, evt event) outcome {
		fmt.Printf("\n%s\n", desc)
		o := deliver(evt, delays)
		printAttempts(o)
		if !o.Delivered {
			last := o.Attempts[len(o.Attempts)-1]
			fate := "重试用尽，进死信"
			if last.Status >= 400 && last.Status < 500 {
				fate = "4xx 明确拒绝，不重试，直接进死信"
			}
			fmt.Printf("   -> %s\n", fate)
			appendDLQ(evt, fmt.Sprintf("HTTP %d %s", last.Status, last.Body))
		}
		return o
	}

	fmt.Println("\n=== 1. 正常推送 ===")
	send("平台推 order.paid（evt_1001）", event{"evt_1001", "order.paid", 20000})

	fmt.Println("\n=== 2. 平台重试导致同一事件再次到达 ===")
	send("同一条 evt_1001 又投一次（模拟首次 200 但平台没收到响应、重试）", event{"evt_1001", "order.paid", 20000})

	fmt.Println("\n=== 3. 商家连续 3 次 500，重试台阶走完 ===")
	m.mu.Lock()
	m.failTimes = 3
	m.mu.Unlock()
	send("平台推 order.refunded（evt_1002），商家库忙", event{"evt_1002", "order.refunded", 5000})

	fmt.Println("\n=== 4. 死信里的东西，要能手动重放 ===")
	for _, evt := range readDLQ() {
		fmt.Printf("死信队列读到 %s（%s），重放：\n", evt.ID, evt.Type)
		o := deliver(evt, delays)
		printAttempts(o)
		if o.Delivered {
			fmt.Println("   -> 重放成功，商家已执行一次")
		}
	}

	fmt.Println("\n=== 5. 被篡改和被重放的包，商家怎么挡 ===")
	tampered := []byte(`{"event_id":"evt_1003","type":"order.paid","amount":99000}`)
	ts := time.Now().UTC().Format(time.RFC3339)
	sig := sign(ts, []byte(`{"event_id":"evt_1003","type":"order.paid","amount":20000}`))
	req, _ := http.NewRequest("POST", "http://"+merchant+"/webhook", bytes.NewReader(tampered))
	req.Header.Set("X-Event-Id", "evt_1003")
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", sig) // 用真事件的签名，配改过的正文
	resp, _ := http.DefaultClient.Do(req)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("正文被改（金额 20000->99000），沿用原签名 -> %d %s\n", resp.StatusCode, strings.TrimSpace(string(b)))

	old := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	body := []byte(`{"event_id":"evt_1004","type":"order.paid","amount":20000}`)
	req, _ = http.NewRequest("POST", "http://"+merchant+"/webhook", bytes.NewReader(body))
	req.Header.Set("X-Event-Id", "evt_1004")
	req.Header.Set("X-Timestamp", old)
	req.Header.Set("X-Signature", sign(old, body)) // 签名完全正确，只是包是 10 分钟前的
	resp, _ = http.DefaultClient.Do(req)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("10 分钟前的旧包重放（签名本身有效）      -> %d %s\n", resp.StatusCode, strings.TrimSpace(string(b)))

	resp, _ = http.Get("http://" + merchant + "/stats")
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("\n商家统计：%s", string(b))
	fmt.Println("这 8 次里有重试、有重复、有伪造：真正执行业务的只有 2 次（evt_1001 与重放的 evt_1002）。")
}
