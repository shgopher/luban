// 50.5 告警：Alertmanager 的 webhook 接收端。
//
// 它只做统计：一共收到几次通知、每次通知里打包了几条告警。
// 「降噪有没有生效」不看配置写了什么，只看这个计数器 —— 配置写对但路由不生效，
// 通知条数不会骗人。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

type webhookAlert struct {
	Labels map[string]string `json:"labels"`
	Status string            `json:"status"`
}

type webhookPayload struct {
	Status string         `json:"status"`
	Alerts []webhookAlert `json:"alerts"`
}

type call struct {
	At     time.Time `json:"at"`
	Alerts int       `json:"alerts"`
	Names  []string  `json:"alertnames"`
	Run    string    `json:"run"`
}

type store struct {
	mu        sync.Mutex
	calls     []call
	total     int
	voidCalls int
}

func (s *store) add(p webhookPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(p.Alerts))
	seen := map[string]bool{}
	run := ""
	for _, a := range p.Alerts {
		if n := a.Labels["alertname"]; !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
		if run == "" {
			run = a.Labels["run"]
		}
	}
	s.calls = append(s.calls, call{At: time.Now(), Alerts: len(p.Alerts), Names: names, Run: run})
	s.total += len(p.Alerts)
}

func main() {
	addr := flag.String("addr", ":9300", "监听地址")
	flag.Parse()

	s := &store{}
	http.HandleFunc("/hook", func(w http.ResponseWriter, r *http.Request) {
		var p webhookPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.add(p)
		w.WriteHeader(http.StatusOK)
	})

	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"notifications": len(s.calls),
			"alerts_total":  s.total,
			"void_calls":    s.voidCalls,
			"calls":         s.calls,
		})
	})

	// /void 是一个「黑洞接收端」：配置写错时告警会被路由到这里，只看通知条数
	// 的人不会发现，只有对比 void_calls 才看得出来。
	http.HandleFunc("/void", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.voidCalls++
		s.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	http.HandleFunc("/reset", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls = nil
		s.total = 0
		s.voidCalls = 0
		s.mu.Unlock()
		fmt.Fprintln(w, "reset")
	})

	log.Printf("webhook receiver listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
