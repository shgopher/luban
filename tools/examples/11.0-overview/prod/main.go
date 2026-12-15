package main

// 生产层：把五条路径的判定规则包成真实 HTTP 服务。
// 启动前过配置基线（回环绑定 / strict / 0600），任一不满足退出码 2；
// /evidence 读真实 Linux /proc，这部分数值随机器变化，不参与两端逐字比对。

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	baselineLoopback = "127.0.0.1:"
	baselineMode     = "strict"
)

type config struct {
	bind string
	mode string
}

func loadConfig(path string) (config, error) {
	st, err := os.Stat(path)
	if err != nil {
		return config{}, fmt.Errorf("config not found: %s", path)
	}
	if st.Mode().Perm() != 0600 {
		return config{}, fmt.Errorf("config mode must be 0600, got %04o", st.Mode().Perm())
	}
	f, err := os.Open(path)
	if err != nil {
		return config{}, err
	}
	defer f.Close()
	cfg := config{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			return config{}, fmt.Errorf("bad config line: %s", line)
		}
		switch kv[0] {
		case "BIND":
			cfg.bind = kv[1]
		case "MODE":
			cfg.mode = kv[1]
		}
	}
	return cfg, nil
}

func baseline(cfg config) error {
	if !strings.HasPrefix(cfg.bind, baselineLoopback) {
		return fmt.Errorf("bind must be loopback (%s), got %s", baselineLoopback, cfg.bind)
	}
	if cfg.mode != baselineMode {
		return fmt.Errorf("mode must be %s, got %s", baselineMode, cfg.mode)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func param(r *http.Request, name string, def int) (int, bool) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func badParam(w http.ResponseWriter, name string) {
	w.WriteHeader(http.StatusBadRequest)
	writeJSON(w, struct {
		Error string `json:"error"`
		Param string `json:"param"`
	}{"bad-param", name})
}

type schedResult struct {
	Workers int    `json:"workers"`
	CostUS  int    `json:"cost_us"`
	TotalUS int    `json:"total_us"`
	Verdict string `json:"verdict"`
}

func schedHandler(w http.ResponseWriter, r *http.Request) {
	workers, ok := param(r, "workers", 16)
	if !ok {
		badParam(w, "workers")
		return
	}
	requests, ok := param(r, "requests", 1000)
	if !ok {
		badParam(w, "requests")
		return
	}
	cost := 4
	verdict := "warm"
	if workers*4 > 128 {
		cost = 22
		verdict = "cold"
	}
	writeJSON(w, schedResult{workers, cost, requests * cost, verdict})
}

type memResult struct {
	Free    int  `json:"free"`
	After   int  `json:"after"`
	Short   int  `json:"short"`
	Reclaim int  `json:"reclaim"`
	Gap     int  `json:"gap"`
	OOM     bool `json:"oom"`
}

func memHandler(w http.ResponseWriter, r *http.Request) {
	free, ok := param(r, "free", 600)
	if !ok {
		badParam(w, "free")
		return
	}
	request, ok := param(r, "request", 400)
	if !ok {
		badParam(w, "request")
		return
	}
	cache, ok := param(r, "cache", 900)
	if !ok {
		badParam(w, "cache")
		return
	}
	min, ok := param(r, "min", 256)
	if !ok {
		badParam(w, "min")
		return
	}
	after := free - request
	short, got, gap := 0, 0, 0
	if after < min {
		short = min - after
		got = short
		if cache < got {
			got = cache
		}
		gap = short - got
	}
	writeJSON(w, memResult{free, after, short, got, gap, gap > 0})
}

type ioResult struct {
	Moves    int    `json:"moves"`
	CPUCopy  int    `json:"cpu_copy"`
	Calls    int    `json:"calls"`
	CPUMiB   int    `json:"cpu_mib"`
	PathName string `json:"path"`
}

func ioHandler(w http.ResponseWriter, r *http.Request) {
	pathName := r.URL.Query().Get("path")
	moves, cpu, calls := 4, 2, 2
	switch pathName {
	case "sendfile":
		moves, cpu, calls = 3, 1, 1
	case "sendfile+SG":
		moves, cpu, calls = 2, 0, 1
	case "", "read+write":
		pathName = "read+write"
	default:
		badParam(w, "path")
		return
	}
	n, ok := param(r, "n", 3)
	if !ok {
		badParam(w, "n")
		return
	}
	size, ok := param(r, "size", 12)
	if !ok {
		badParam(w, "size")
		return
	}
	writeJSON(w, ioResult{moves * n, cpu * n, calls * n, cpu * n * size, pathName})
}

type irqResult struct {
	US   int    `json:"us"`
	WA   int    `json:"wa"`
	SI   int    `json:"si"`
	Hint string `json:"hint"`
}

func irqHandler(w http.ResponseWriter, r *http.Request) {
	us, ok := param(r, "us", 40)
	if !ok {
		badParam(w, "us")
		return
	}
	wa, ok := param(r, "wa", 10)
	if !ok {
		badParam(w, "wa")
		return
	}
	si, ok := param(r, "si", 6)
	if !ok {
		badParam(w, "si")
		return
	}
	hint := "看 /proc/interrupts"
	if si >= 5 {
		hint = "NET_RX"
	} else if wa >= 20 {
		hint = "看 D 状态与存储"
	}
	writeJSON(w, irqResult{us, wa, si, hint})
}

type netResult struct {
	Total     int `json:"total"`
	Link      int `json:"link"`
	Ring      int `json:"ring"`
	Netfilter int `json:"netfilter"`
	Accept    int `json:"accept"`
	Unread    int `json:"unread"`
	Read      int `json:"read"`
	Seen      int `json:"tcpdump_visible"`
}

func netHandler(w http.ResponseWriter, r *http.Request) {
	total, ok := param(r, "total", 10)
	if !ok || total > 10 {
		badParam(w, "total")
		return
	}
	stopped := map[int]string{2: "link", 4: "ring", 6: "netfilter", 7: "accept", 9: "netfilter", 10: "recvq"}
	res := netResult{Total: total}
	seen := 0
	for i := 1; i <= total; i++ {
		where, stoppedHere := stopped[i]
		if where == "link" || where == "ring" {
			switch where {
			case "link":
				res.Link++
			case "ring":
				res.Ring++
			}
			continue
		}
		seen++
		if stoppedHere {
			switch where {
			case "netfilter":
				res.Netfilter++
			case "accept":
				res.Accept++
			case "recvq":
				res.Unread++
			}
			continue
		}
		res.Read++
	}
	res.Seen = seen
	writeJSON(w, res)
}

func evidenceHandler(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	files := []struct {
		name string
		path string
	}{
		{"meminfo", "/proc/meminfo"},
		{"stat", "/proc/stat"},
		{"softnet_stat", "/proc/net/softnet_stat"},
	}
	for _, f := range files {
		data, err := os.ReadFile(f.path)
		if err != nil {
			http.Error(w, "proc_unavailable: "+f.path, http.StatusServiceUnavailable)
			return
		}
		lines := strings.Split(string(data), "\n")
		end := 3
		if len(lines) < end {
			end = len(lines)
		}
		b.WriteString("# " + f.name + "\n")
		b.WriteString(strings.Join(lines[:end], "\n") + "\n")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func main() {
	if len(os.Args) != 3 || os.Args[1] != "-config" {
		fmt.Println("usage: server -config <path>")
		os.Exit(2)
	}
	cfg, err := loadConfig(os.Args[2])
	if err != nil {
		fmt.Println("STARTUP ERROR: BASELINE FAIL:", err)
		os.Exit(2)
	}
	if err := baseline(cfg); err != nil {
		fmt.Println("STARTUP ERROR: BASELINE FAIL:", err)
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", cfg.bind)
	if err != nil {
		fmt.Println("STARTUP ERROR: LISTEN FAIL:", err)
		os.Exit(3)
	}
	defer ln.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, struct {
			Service string `json:"service"`
			Mode    string `json:"mode"`
		}{"kernel-overview", cfg.mode})
	})
	mux.HandleFunc("/path/sched", schedHandler)
	mux.HandleFunc("/path/mem", memHandler)
	mux.HandleFunc("/path/io", ioHandler)
	mux.HandleFunc("/path/irq", irqHandler)
	mux.HandleFunc("/path/net", netHandler)
	mux.HandleFunc("/evidence", evidenceHandler)
	mux.HandleFunc("/shutdown", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, struct {
			Shutdown string `json:"shutdown"`
		}{"ok"})
		go func() {
			time.Sleep(80 * time.Millisecond)
			os.Exit(0)
		}()
	})
	fmt.Println("READY", cfg.bind, cfg.mode)
	if err := http.Serve(ln, mux); err != nil {
		fmt.Println("SERVE ERROR:", err)
		os.Exit(4)
	}
}
