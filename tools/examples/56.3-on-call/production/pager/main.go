package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 最小值班网关：接 Alertmanager 的 webhook，按时间盒呼叫 primary → secondary → manager → director。
// 它替的是 PagerDuty / Grafana OnCall 在真实团队里的那一段“page + ack + 升级”逻辑。
type webhook struct {
	Receiver    string            `json:"receiver"`
	Status      string            `json:"status"`
	GroupLabels map[string]string `json:"groupLabels"`
	Alerts      []struct {
		Status string            `json:"status"`
		Labels map[string]string `json:"labels"`
	} `json:"alerts"`
}

type incident struct {
	name    string
	start   time.Time
	tier    int
	pages   int
	acked   bool
	ackBy   string
	ackedAt time.Duration
	closed  bool
	backup  bool
	stop    chan struct{}
	once    sync.Once
}

func (i *incident) stopLoop() { i.once.Do(func() { close(i.stop) }) }

type gateway struct {
	mu    sync.Mutex
	cur   *incident
	step  time.Duration
	tiers []string
}

// autoPages 按时间盒自动升级：每过 step 没人 ack，就叫下一层。
func (g *gateway) autoPages(inc *incident) {
	for {
		select {
		case <-inc.stop:
			return
		case <-time.After(g.step):
			g.mu.Lock()
			if g.cur != inc || inc.acked || inc.closed {
				g.mu.Unlock()
				return
			}
			next := inc.tier + 1
			if next >= len(g.tiers) {
				if !inc.backup {
					inc.backup = true
					fmt.Printf("+%ds  无人 ack：四层都叫过，仍未接 → 触发备用流程（二线负责人/事故响应）\n",
						int(time.Since(inc.start)/time.Second))
				}
				g.mu.Unlock()
				return
			}
			inc.tier = next
			inc.pages++
			fmt.Printf("+%ds  page %-22s 上一位未 ack，升级\n", next*int(g.step/time.Second), g.tiers[next])
			g.mu.Unlock()
		}
	}
}

func (g *gateway) handleWebhook(w http.ResponseWriter, r *http.Request) {
	var wh webhook
	if err := json.NewDecoder(r.Body).Decode(&wh); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if wh.Status == "resolved" {
		if g.cur != nil && !g.cur.closed {
			g.cur.closed = true
			g.cur.stopLoop()
			fmt.Printf("收到 resolved：%s 结束（本次共 %d 次呼叫）\n", g.cur.name, g.cur.pages)
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	name := wh.GroupLabels["alertname"]
	if name == "" && len(wh.Alerts) > 0 {
		name = wh.Alerts[0].Labels["alertname"]
	}
	if g.cur != nil && !g.cur.closed {
		fmt.Printf("重复 firing 通知：忽略（%s 已在进行中）\n", g.cur.name)
		return
	}
	inc := &incident{name: name, start: time.Now(), pages: 1, stop: make(chan struct{})}
	g.cur = inc
	fmt.Printf("收到 firing：%s（%d 条 alert）\n", name, len(wh.Alerts))
	fmt.Printf("+0s  page %-22s 首轮\n", g.tiers[0])
	go g.autoPages(inc)
	w.WriteHeader(http.StatusOK)
}

func (g *gateway) handleAck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who string `json:"who"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Who == "" {
		http.Error(w, `需要 {"who":"primary(order)"}`, http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur == nil || g.cur.closed {
		http.Error(w, "没有进行中的事故", http.StatusConflict)
		return
	}
	if g.cur.acked {
		fmt.Fprintf(w, "已经由 %s ack，不重复记\n", g.cur.ackBy)
		return
	}
	g.cur.acked = true
	g.cur.ackBy = req.Who
	g.cur.ackedAt = time.Since(g.cur.start)
	g.cur.stopLoop()
	fmt.Printf("+%ds  %s ack，停止升级\n", int(g.cur.ackedAt/time.Second), g.cur.ackBy)
	fmt.Fprintf(w, "ack ok: %s\n", req.Who)
}

func (g *gateway) handleEscalate(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur == nil || g.cur.closed || g.cur.acked {
		http.Error(w, "没有可升级的事故", http.StatusConflict)
		return
	}
	next := g.cur.tier + 1
	if next >= len(g.tiers) {
		g.cur.backup = true
		fmt.Printf("+%ds  手动升级：已经到最后一层，转备用流程（二线负责人/事故响应）\n",
			int(time.Since(g.cur.start)/time.Second))
		fmt.Fprintln(w, "redirect: 备用流程")
		return
	}
	g.cur.tier = next
	g.cur.pages++
	fmt.Printf("+%ds  page %-22s 手动升级（不等超时）\n", int(time.Since(g.cur.start)/time.Second), g.tiers[next])
	fmt.Fprintf(w, "escalated: %s\n", g.tiers[next])
}

func (g *gateway) handleReset(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur != nil && !g.cur.closed {
		g.cur.closed = true
		g.cur.stopLoop()
	}
	g.cur = nil
	fmt.Println("reset：清空当前事故（演练用）")
	fmt.Fprintln(w, "reset ok")
}

func (g *gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ok")
}

func main() {
	listen := flag.String("listen", ":9102", "监听地址")
	timeout := flag.Duration("step", 5*time.Second, "每层等多久就升级（演示压缩：5s 代表 5 分钟）")
	tierStr := flag.String("tiers", "primary(order),secondary(platform),manager,director", "升级层的顺序")
	flag.Parse()

	g := &gateway{step: *timeout, tiers: strings.Split(*tierStr, ",")}
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", g.handleWebhook)
	mux.HandleFunc("/ack", g.handleAck)
	mux.HandleFunc("/escalate", g.handleEscalate)
	mux.HandleFunc("/reset", g.handleReset)
	mux.HandleFunc("/healthz", g.handleHealth)
	fmt.Printf("pager gateway listening on %s, step=%s (演示压缩：5s 代表 5 分钟), tiers=%v\n", *listen, *timeout, g.tiers)
	log.Fatal(http.ListenAndServe(*listen, mux))
}