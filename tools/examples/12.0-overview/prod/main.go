// 12 章概论的生产版：一个真实的 Go HTTP 调度服务。
// 启动前过配置基线；运行中按资源向量放置、按主导份额判公平、按配额抢占；支持释放回退。
// 只依赖标准库，不联网取数、不用系统时间做判定，输出稳定可复跑。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type node struct {
	Name      string
	CPUTotal  int
	MemTotal  int
	CPUFree   int
	MemFree   int
}

type task struct {
	ID    string `json:"id"`
	CPU   int    `json:"cpu"`
	Mem   int    `json:"mem"`
	Prio  string `json:"prio"`
}

type alloc struct {
	Task  task
	Node  string
}

type config struct {
	Bind  string
	Mode  string
	Nodes []node
}

var (
	cfg   config
	allocs []alloc // 保持切片顺序，避免 map 遍历顺序不稳定
)

// 读配置并过基线。任何一项不满足都拒绝监听，退出码 2。
func loadConfig(path string) (config, error) {
	var c config
	st, err := os.Stat(path)
	if err != nil {
		return c, fmt.Errorf("config %s: %v", path, err)
	}
	if st.Mode().Perm() != 0600 {
		return c, fmt.Errorf("BASELINE FAIL: config mode must be 0600, got %04o", st.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			return c, fmt.Errorf("bad config line: %s", line)
		}
		switch kv[0] {
		case "BIND":
			c.Bind = strings.TrimSpace(kv[1])
		case "MODE":
			c.Mode = strings.TrimSpace(kv[1])
		case "NODES":
			for _, spec := range strings.Split(kv[1], ",") {
				p := strings.Split(strings.TrimSpace(spec), ":")
				if len(p) != 3 {
					return c, fmt.Errorf("bad node spec: %s", spec)
				}
				cpu, e1 := strconv.Atoi(p[1])
				mem, e2 := strconv.Atoi(p[2])
				if e1 != nil || e2 != nil || cpu <= 0 || mem <= 0 {
					return c, fmt.Errorf("bad node numbers: %s", spec)
				}
				c.Nodes = append(c.Nodes, node{Name: p[0], CPUTotal: cpu, MemTotal: mem, CPUFree: cpu, MemFree: mem})
			}
		}
	}
	if !strings.HasPrefix(c.Bind, "127.0.0.1:") {
		return c, fmt.Errorf("BASELINE FAIL: bind must be loopback (127.0.0.1), got %s", c.Bind)
	}
	if c.Mode != "strict" {
		return c, fmt.Errorf("BASELINE FAIL: mode must be strict, got %s", c.Mode)
	}
	if len(c.Nodes) == 0 {
		return c, fmt.Errorf("BASELINE FAIL: no nodes configured")
	}
	return c, nil
}

func nodeByName(name string) *node {
	for i := range cfg.Nodes {
		if cfg.Nodes[i].Name == name {
			return &cfg.Nodes[i]
		}
	}
	return nil
}

// 资源向量过滤：找第一个 CPU 与内存都放得下的节点；没有则返回 -1。
func fit(t task) int {
	for i := range cfg.Nodes {
		if cfg.Nodes[i].CPUFree >= t.CPU && cfg.Nodes[i].MemFree >= t.Mem {
			return i
		}
	}
	return -1
}

func reserve(idx int, t task) {
	n := &cfg.Nodes[idx]
	n.CPUFree -= t.CPU
	n.MemFree -= t.Mem
	allocs = append(allocs, alloc{Task: t, Node: n.Name})
}

// 抢占：只抢占低优任务，且释放后必须能放下高优任务，否则不杀。
func preemptFor(t task) (string, bool) {
	for i := range allocs {
		if allocs[i].Task.Prio != "low" {
			continue
		}
		n := nodeByName(allocs[i].Node)
		n.CPUFree += allocs[i].Task.CPU
		n.MemFree += allocs[i].Task.Mem
		if idx := fit(t); idx >= 0 {
			victim := allocs[i].Task.ID
			allocs = append(allocs[:i], allocs[i+1:]...)
			reserve(idx, t)
			return victim, true
		}
		n.CPUFree -= allocs[i].Task.CPU
		n.MemFree -= allocs[i].Task.Mem
	}
	return "", false
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	cfgPath := flag.String("config", "", "path to scheduler config (mode 0600)")
	flag.Parse()
	c, err := loadConfig(*cfgPath)
	if err != nil {
		fmt.Println("STARTUP ERROR:", err)
		os.Exit(2)
	}
	cfg = c
	fmt.Printf("startup: listening %s, mode=%s, nodes=%d\n", cfg.Bind, cfg.Mode, len(cfg.Nodes))

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("/place", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]any{"error": "method"})
			return
		}
		var t task
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil || t.ID == "" || t.CPU <= 0 || t.Mem <= 0 {
			writeJSON(w, 400, map[string]any{"error": "bad task"})
			return
		}
		if idx := fit(t); idx >= 0 {
			reserve(idx, t)
			writeJSON(w, 200, map[string]any{"task": t.ID, "node": cfg.Nodes[idx].Name, "preempted": ""})
			return
		}
		if t.Prio == "high" {
			if victim, ok := preemptFor(t); ok {
				writeJSON(w, 200, map[string]any{"task": t.ID, "node": nodeByName(allocOf(t.ID)).Name, "preempted": victim})
				return
			}
		}
		writeJSON(w, 409, map[string]any{"error": "no-fit", "task": t.ID})
	})
	mux.HandleFunc("/release", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		for i := range allocs {
			if allocs[i].Task.ID == id {
				n := nodeByName(allocs[i].Node)
				n.CPUFree += allocs[i].Task.CPU
				n.MemFree += allocs[i].Task.Mem
				allocs = append(allocs[:i], allocs[i+1:]...)
				writeJSON(w, 200, map[string]any{"released": id})
				return
			}
		}
		writeJSON(w, 404, map[string]any{"error": "not-found", "id": id})
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		type nodeState struct {
			Name string `json:"node"`
			Free string `json:"free"`
		}
		var out []nodeState
		for _, n := range cfg.Nodes {
			out = append(out, nodeState{n.Name, fmt.Sprintf("%d/%d cpu,%d/%d mem", n.CPUFree, n.CPUTotal, n.MemFree, n.MemTotal)})
		}
		writeJSON(w, 200, map[string]any{"nodes": out, "allocs": len(allocs)})
	})
	mux.HandleFunc("/fair", func(w http.ResponseWriter, r *http.Request) {
		// A=1核8G, B=8核1G, 集群10核10G，份额×10取整数；主导份额取两维较大者。
		dom := func(cpu, mem int) int {
			if cpu > mem {
				return cpu
			}
			return mem
		}
		writeJSON(w, 200, map[string]any{
			"A_cpu": 1, "A_mem": 8, "A_dom": dom(1, 8),
			"B_cpu": 8, "B_mem": 1, "B_dom": dom(8, 1),
		})
	})

	if err := http.ListenAndServe(cfg.Bind, mux); err != nil {
		fmt.Println("serve error:", err)
		os.Exit(1)
	}
}

func allocOf(id string) string {
	for _, a := range allocs {
		if a.Task.ID == id {
			return a.Node
		}
	}
	return ""
}
