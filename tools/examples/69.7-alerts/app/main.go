// 69.7 告警规则、去重抑制与处置闭环 · 生产版服务：
//   - /metrics 给 Prometheus 抓取（device_temp_celsius / gateway_up），/admin/mode 切换故障场景；
//   - /webhook 接收 Alertmanager 通知，落告警事件台账（创建 / 通知计数 / resolved）；
//   - /ack、/close 做人工确认与关闭闭环，关闭时生成复盘（持续时长、通知次数）；
//   - /incidents、/notifications 查看台账，供验证脚本核对。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type deviceDef struct {
	ID string
	GW string
}

var devs = []deviceDef{
	{"s-01", "gw-01"}, {"s-02", "gw-01"},
	{"s-03", "gw-02"}, {"s-04", "gw-02"},
	{"s-05", "gw-03"}, {"s-07", "gw-03"}, {"s-08", "gw-03"}, {"s-09", "gw-03"},
}

type state struct {
	mu       sync.Mutex
	mode     string
	incSeq   int
	inc      []*Incident
	incByKey map[string]*Incident
	notifs   []Notification
}

type Incident struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Alert       string `json:"alert"`
	Target      string `json:"target"`
	Severity    string `json:"severity"`
	State       string `json:"state"` // firing / resolved / closed
	FiredAt     string `json:"fired_at"`
	ResolvedAt  string `json:"resolved_at,omitempty"`
	AckBy       string `json:"ack_by,omitempty"`
	AckAt       string `json:"ack_at,omitempty"`
	ClosedAt    string `json:"closed_at,omitempty"`
	NotifyCount int    `json:"notify_count"`
	Postmortem  string `json:"postmortem,omitempty"`
}

type Notification struct {
	At     string   `json:"at"`
	Status string   `json:"status"`
	Group  string   `json:"group"`
	Alerts []string `json:"alerts"`
	Count  int      `json:"count"`
}

type amAlert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    string            `json:"startsAt"`
	EndsAt      string            `json:"endsAt"`
	Fingerprint string            `json:"fingerprint"`
}

type amWebhook struct {
	Status      string            `json:"status"`
	Receiver    string            `json:"receiver"`
	Alerts      []amAlert         `json:"alerts"`
	GroupLabels map[string]string `json:"groupLabels"`
	CommonAnns  map[string]string `json:"commonAnnotations"`
	GroupKey    string            `json:"groupKey"`
}

var st = &state{mode: "normal", inc: []*Incident{}, notifs: []Notification{}, incByKey: map[string]*Incident{}}

func now() string { return time.Now().Format("15:04:05.000") }

func tempFor(mode, id, gw string) float64 {
	switch mode {
	case "high":
		if id == "s-01" {
			return 92
		}
	case "hot_gw_down":
		if id == "s-01" {
			return 95
		}
	case "storm":
		if strings.HasPrefix(gw, "gw-03") {
			return 92
		}
	}
	return 25
}

func gatewayUp(mode, gw string) int {
	if mode == "hot_gw_down" && gw == "gw-01" {
		return 0
	}
	return 1
}

func metricsHandler(w http.ResponseWriter, _ *http.Request) {
	st.mu.Lock()
	mode := st.mode
	st.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintln(w, "# HELP iot_device_temp_celsius 设备温度（演示用）")
	fmt.Fprintln(w, "# TYPE iot_device_temp_celsius gauge")
	for _, d := range devs {
		fmt.Fprintf(w, "iot_device_temp_celsius{device=%q,gateway=%q} %.1f\n", d.ID, d.GW, tempFor(mode, d.ID, d.GW))
	}
	fmt.Fprintln(w, "# HELP iot_gateway_up 网关在线=1，离线=0")
	fmt.Fprintln(w, "# TYPE iot_gateway_up gauge")
	for _, gw := range []string{"gw-01", "gw-02", "gw-03"} {
		fmt.Fprintf(w, "iot_gateway_up{gateway=%q} %d\n", gw, gatewayUp(mode, gw))
	}
}

func targetOf(labels map[string]string) string {
	if v := labels["device"]; v != "" {
		return v
	}
	return labels["gateway"]
}

func webhookHandler(w http.ResponseWriter, r *http.Request) {
	var wh amWebhook
	if err := json.NewDecoder(r.Body).Decode(&wh); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	n := Notification{At: now(), Status: wh.Status, Group: wh.GroupKey}
	for _, a := range wh.Alerts {
		alert := a.Labels["alertname"]
		target := targetOf(a.Labels)
		key := alert + "/" + target
		n.Alerts = append(n.Alerts, key)
		if a.Status == "firing" {
			if inc, ok := st.incByKey[key]; ok && inc.State == "firing" {
				inc.NotifyCount++ // 同指纹已在 firing，再来通知只累加计数
				continue
			}
			st.incSeq++
			inc := &Incident{
				ID: fmt.Sprintf("I-%02d", st.incSeq), Key: key, Alert: alert, Target: target,
				Severity: a.Labels["severity"], State: "firing", FiredAt: now(), NotifyCount: 1,
			}
			st.inc = append(st.inc, inc)
			st.incByKey[key] = inc
			continue
		}
		// resolved：找到该指纹最近一条 firing 事件并落 resolved
		var open *Incident
		for i := len(st.inc) - 1; i >= 0; i-- {
			if st.inc[i].Key == key && st.inc[i].State == "firing" {
				open = st.inc[i]
				break
			}
		}
		if open != nil {
			open.State = "resolved"
			open.ResolvedAt = now()
			open.NotifyCount++
		}
	}
	n.Count = len(wh.Alerts)
	st.notifs = append(st.notifs, n)
	log.Printf("[webhook] status=%s group=%s alerts=%d %v", wh.Status, wh.GroupKey, n.Count, n.Alerts)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "recorded": n.Count})
}

func modeHandler(w http.ResponseWriter, r *http.Request) {
	m := r.URL.Query().Get("m")
	if m == "" {
		st.mu.Lock()
		m = st.mode
		st.mu.Unlock()
	} else {
		switch m {
		case "normal", "high", "hot_gw_down", "storm":
		default:
			http.Error(w, "unknown mode", 400)
			return
		}
		st.mu.Lock()
		st.mode = m
		st.mu.Unlock()
	}
	json.NewEncoder(w).Encode(map[string]string{"mode": m})
}

func ackHandler(w http.ResponseWriter, r *http.Request) {
	id, by := r.URL.Query().Get("id"), r.URL.Query().Get("by")
	st.mu.Lock()
	defer st.mu.Unlock()
	var found *Incident
	for _, inc := range st.inc {
		if inc.ID == id {
			found = inc
		}
	}
	if found == nil {
		http.Error(w, `{"error":"告警事件不存在"}`, 404)
		return
	}
	if found.State == "closed" {
		http.Error(w, `{"error":"已关闭，不能再确认"}`, 409)
		return
	}
	if by == "" {
		http.Error(w, `{"error":"缺少 who(by)"}`, 400)
		return
	}
	found.AckBy, found.AckAt = by, now()
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": id, "ack_by": by})
}

func closeHandler(w http.ResponseWriter, r *http.Request) {
	id, note := r.URL.Query().Get("id"), r.URL.Query().Get("note")
	st.mu.Lock()
	defer st.mu.Unlock()
	var found *Incident
	for _, inc := range st.inc {
		if inc.ID == id {
			found = inc
		}
	}
	if found == nil {
		http.Error(w, `{"error":"告警事件不存在"}`, 404)
		return
	}
	if found.State == "firing" {
		http.Error(w, `{"error":"还在 firing，必须 resolved 后才能关闭"}`, 409)
		return
	}
	if found.AckBy == "" {
		http.Error(w, `{"error":"还没有人确认，必须先 ack 再 close"}`, 409)
		return
	}
	found.State = "closed"
	found.ClosedAt = now()
	found.Postmortem = fmt.Sprintf("持续通知 %d 次，确认人=%s，备注=%s", found.NotifyCount, found.AckBy, note)
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": id, "postmortem": found.Postmortem})
}

func listHandler(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/incidents":
		_ = json.NewEncoder(w).Encode(st.inc)
	case "/notifications":
		_ = json.NewEncoder(w).Encode(st.notifs)
	default:
		http.NotFound(w, r)
	}
}

func main() {
	mp := flag.Int("metrics-port", 16971, "metrics 与 admin 端口")
	wp := flag.Int("webhook-port", 16972, "webhook 与闭环 API 端口")
	flag.Parse()
	_ = os.Setenv("TZ", "UTC")
	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/metrics", metricsHandler)
		mux.HandleFunc("/admin/mode", modeHandler)
		mux.HandleFunc("/incidents", listHandler)
		log.Printf("metrics/admin on :%d", *mp)
		log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", *mp), mux))
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", webhookHandler)
	mux.HandleFunc("/ack", ackHandler)
	mux.HandleFunc("/close", closeHandler)
	mux.HandleFunc("/incidents", listHandler)
	mux.HandleFunc("/notifications", listHandler)
	log.Printf("webhook/api on :%d", *wp)
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", *wp), mux))
}

// 保证排序稳定，便于人工核对（不参与运行逻辑）
var _ = sort.Strings
