// 生产版演示：审计哈希链 + 失败登录检测 + 漏洞 SLA 的 Go HTTP 服务。
// 审计日志按行追加到 AUDIT_FILE；/verify 每次重读重算，发现篡改返回 409 和断链位置。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type event struct {
	Seq    int    `json:"seq"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Object string `json:"object"`
	Result string `json:"result"`
	Prev   string `json:"prev"`
	Hash   string `json:"hash"`
}

func digest(e event) string {
	raw := fmt.Sprintf("%d|%s|%s|%s|%s|%s", e.Seq, e.Actor, e.Action, e.Object, e.Result, e.Prev)
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func readLog(path string) ([]event, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []event
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var e event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "18092"
	}
	path := os.Getenv("AUDIT_FILE")
	if path == "" {
		path = "/tmp/luban-38.13-audit.log"
	}
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var in event
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		logs, err := readLog(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		prev := "GENESIS"
		if len(logs) > 0 {
			prev = logs[len(logs)-1].Hash
		}
		e := event{Seq: len(logs) + 1, Actor: in.Actor, Action: in.Action, Object: in.Object, Result: in.Result, Prev: prev}
		e.Hash = digest(e)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer f.Close()
		line, _ := json.Marshal(e)
		f.Write(append(line, '\n'))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(e)
	})
	mux.HandleFunc("/verify", func(w http.ResponseWriter, r *http.Request) {
		logs, err := readLog(path)
		if err != nil {
			http.Error(w, "parse error: "+err.Error(), http.StatusConflict)
			return
		}
		prev := "GENESIS"
		for i, e := range logs {
			if e.Prev != prev || e.Hash != digest(e) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				fmt.Fprintf(w, `{"ok":false,"broken_at":%d,"count":%d}`+"\n", i+1, len(logs))
				return
			}
			prev = e.Hash
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"count":%d}`+"\n", len(logs))
	})
	mux.HandleFunc("/detect", func(w http.ResponseWriter, r *http.Request) {
		logs, _ := readLog(path)
		fails := map[string]int{}
		for _, e := range logs {
			if e.Action == "login" && e.Result == "fail" {
				fails[e.Actor]++
			}
		}
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(fails)
		fmt.Fprintf(w, `{"window":"all","threshold":3,"fails":%s}`+"\n", b)
	})
	mux.HandleFunc("/vulns", func(w http.ResponseWriter, r *http.Request) {
		scan := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		today := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
		type v struct{ ID, Sev string; Days int }
		list := []v{{"CVE-2026-1001", "严重", 7}, {"CVE-2026-1002", "高", 14}, {"CVE-2026-1003", "高", 30}}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, "[")
		for i, x := range list {
			if i > 0 { fmt.Fprint(w, ",") }
			due := scan.AddDate(0, 0, x.Days)
			od := int(today.Sub(due).Hours() / 24)
			if od < 0 { od = 0 }
			fmt.Fprintf(w, `{"id":%q,"sev":%q,"due":%q,"overdue_days":%d}`, x.ID, x.Sev, due.Format("2006-01-02"), od)
		}
		fmt.Fprint(w, "]\n")
	})
	log.Printf("listening :%s audit_file=%s", port, path)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}
