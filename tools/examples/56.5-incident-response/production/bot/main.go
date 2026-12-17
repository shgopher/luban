// 生产版事故编排器：接收 Alertmanager 的 webhook，按严重级别建事故单、去重、发三段通报。
// 只依赖 Go 标准库；数据落盘到 /data/incidents.jsonl，/status 暴露简易状态页。
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type alert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Fingerprint string            `json:"fingerprint"`
}

type payload struct {
	Receiver string  `json:"receiver"`
	Status   string  `json:"status"`
	Alerts   []alert `json:"alerts"`
}

type incident struct {
	ID         string   `json:"id"`
	Severity   string   `json:"severity"`
	Service    string   `json:"service"`
	IC         string   `json:"ic"`
	CommsMin   int      `json:"comms_min"`
	StatusPage bool     `json:"status_page"`
	Impact     string   `json:"impact"`
	Action     string   `json:"action"`
	NextUpdate string   `json:"next_update"`
	Alerts     []string `json:"alerts"`
	CreatedAt  string   `json:"created_at"`
}

type store struct {
	mu        sync.Mutex
	seq       int
	byService map[string]*incident
	all       []*incident
	dataFile  string
}

// severityOf 把告警系统的 severity 标签映射成本节的分级与通报节奏。
func severityOf(labels map[string]string) (sev string, commsMin int, statusPage bool) {
	switch labels["severity"] {
	case "critical":
		return "S1", 15, true
	case "warning":
		return "S3", 60, false
	default:
		return "S4", 120, false
	}
}

func loadStore(path string) *store {
	s := &store{byService: map[string]*incident{}, dataFile: path}
	f, err := os.Open(path)
	if err != nil {
		return s
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var inc incident
		if json.Unmarshal(sc.Bytes(), &inc) != nil || inc.Service == "" {
			continue
		}
		s.seq++
		s.byService[inc.Service] = &inc
		s.all = append(s.all, &inc)
	}
	return s
}

func (s *store) save(inc *incident) {
	_ = os.MkdirAll(filepath.Dir(s.dataFile), 0o755)
	f, err := os.OpenFile(s.dataFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("写盘失败：%v", err)
		return
	}
	defer f.Close()
	b, _ := json.Marshal(inc)
	_, _ = f.Write(append(b, '\n'))
}

func unique(xs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func (s *store) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var p payload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "bad payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	now := time.Now().Format("15:04:05")
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range p.Alerts {
		if a.Status != "firing" {
			continue
		}
		svc := a.Labels["service"]
		if svc == "" {
			svc = "unknown"
		}
		name := a.Labels["alertname"]
		if inc, ok := s.byService[svc]; ok {
			inc.Alerts = unique(append(inc.Alerts, name))
			fmt.Printf("[%s] 重复告警并入 %s service=%s 告警数=%d alert=%s\n",
				now, inc.ID, svc, len(inc.Alerts), name)
			continue
		}
		sev, comms, sp := severityOf(a.Labels)
		impact := a.Annotations["summary"]
		if impact == "" {
			impact = name
		}
		action := a.Annotations["action"]
		if action == "" {
			action = "排查中"
		}
		s.seq++
		inc := &incident{
			ID:         fmt.Sprintf("INC-20261217-%03d", s.seq),
			Severity:   sev,
			Service:    svc,
			IC:         "oncall-" + svc,
			CommsMin:   comms,
			StatusPage: sp,
			Impact:     impact,
			Action:     action,
			NextUpdate: fmt.Sprintf("T+%d 分钟", comms),
			Alerts:     unique([]string{name}),
			CreatedAt:  now,
		}
		s.byService[svc] = inc
		s.all = append(s.all, inc)
		s.save(inc)
		fmt.Printf("[%s] 创建事故 %s 级别=%s service=%s 告警数=%d\n",
			now, inc.ID, inc.Severity, svc, len(inc.Alerts))
		fmt.Printf("【%s 事故】影响：%s｜当前动作：%s｜下次更新：%s\n",
			inc.Severity, inc.Impact, inc.Action, inc.NextUpdate)
	}
	_ = json.NewEncoder(w).Encode(map[string]int{"incidents": len(s.all)})
}

func (s *store) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"incidents": s.all})
}

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	data := flag.String("data", "/data/incidents.jsonl", "事故单落盘路径")
	flag.Parse()
	log.SetFlags(0)
	s := loadStore(*data)
	http.HandleFunc("/webhook", s.handleWebhook)
	http.HandleFunc("/status", s.handleStatus)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	log.Printf("事故编排器启动 addr=%s data=%s 已有事故=%d", *addr, *data, len(s.all))
	if err := http.ListenAndServe(*addr, nil); err != nil {
		log.Fatal(err)
	}
}