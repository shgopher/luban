package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type legacyCustomer struct {
	CUST_NO  string `json:"CUST_NO"`
	STAT     int    `json:"STAT"`     // 0=正常 1=冻结 9=注销
	AMT_UNIT int    `json:"AMT_UNIT"` // 1=元 2=分
	AMT      int64  `json:"AMT"`
}

type customer struct {
	ID          string `json:"id"`
	Frozen      bool   `json:"frozen"`
	AmountCents int64  `json:"amount_cents"`
}

type answer struct {
	ID          string `json:"id"`
	Frozen      bool   `json:"frozen"`
	AmountYuan  int64  `json:"amount_yuan,omitempty"`
	AmountCents int64  `json:"amount_cents,omitempty"`
	ServedBy    string `json:"served_by"`
	Drift       bool   `json:"drift"`
}

type routeConfig struct {
	Route  string `json:"route"`
	DryRun bool   `json:"dry_run"`
}

var rows = map[string]legacyCustomer{
	"c-1001": {CUST_NO: "c-1001", STAT: 0, AMT_UNIT: 1, AMT: 800},
	"c-1002": {CUST_NO: "c-1002", STAT: 1, AMT_UNIT: 2, AMT: 12345},
	"c-1003": {CUST_NO: "c-1003", STAT: 9, AMT_UNIT: 1, AMT: 50},
}

func acl(old legacyCustomer) (customer, error) {
	c := customer{ID: old.CUST_NO}
	switch old.STAT {
	case 0:
	case 1:
		c.Frozen = true
	case 9:
		return customer{}, errors.New("ERR_LEGACY_9: 已注销")
	default:
		return customer{}, fmt.Errorf("ERR_LEGACY_STAT_%d: 未知状态", old.STAT)
	}
	switch old.AMT_UNIT {
	case 1:
		c.AmountCents = old.AMT * 100
	case 2:
		c.AmountCents = old.AMT
	default:
		return customer{}, fmt.Errorf("ERR_LEGACY_UNIT_%d: 未知单位", old.AMT_UNIT)
	}
	return c, nil
}

func naive(old legacyCustomer) customer {
	return customer{ID: old.CUST_NO, Frozen: old.STAT == 1, AmountCents: old.AMT * 100}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func legacyHandler(w http.ResponseWriter, r *http.Request) {
	old, ok := rows[r.URL.Query().Get("id")]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]int{"err_code": 9001})
		return
	}
	writeJSON(w, http.StatusOK, old) // 旧系统只认数字错误码和旧字段名
}

func newHandler(w http.ResponseWriter, r *http.Request) {
	old, ok := rows[r.URL.Query().Get("id")]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	c, err := acl(old)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func loadConfig(path string) (routeConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return routeConfig{}, fmt.Errorf("读取配置 %s 失败: %w", path, err)
	}
	var cfg routeConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return routeConfig{}, fmt.Errorf("解析配置 %s 失败: %w", path, err)
	}
	if cfg.Route != "old" && cfg.Route != "new" {
		return routeConfig{}, fmt.Errorf("配置 %s 的 route=%q 非法，只接受 old/new", path, cfg.Route)
	}
	return cfg, nil
}

func getJSON(base, id string, dst any) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(base + "?id=" + id)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func gatewayHandler(legacyAddr, newAddr, configPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := loadConfig(configPath)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		id := r.URL.Query().Get("id")
		var old legacyCustomer
		if err := getJSON("http://"+legacyAddr+"/legacy/customer", id, &old); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream legacy: " + err.Error()})
			return
		}
		var fresh customer
		if err := getJSON("http://"+newAddr+"/new/customer", id, &fresh); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream new: " + err.Error()})
			return
		}
		want, aclErr := acl(old)
		oldView := naive(old) // 旧网关把 AMT 一律当元
		drift := aclErr != nil || oldView != fresh
		served := cfg.Route
		if cfg.DryRun { // dry-run 只记录差异，不切流
			served = "old"
		}
		fmt.Printf("[DUAL] id=%s old=%+v acl=%+v new=%+v drift=%t route=%s served=%s dry_run=%t\n",
			id, oldView, want, fresh, drift, cfg.Route, served, cfg.DryRun)
		if served == "new" {
			writeJSON(w, http.StatusOK, answer{ID: fresh.ID, Frozen: fresh.Frozen,
				AmountCents: fresh.AmountCents, ServedBy: "new", Drift: drift})
			return
		}
		writeJSON(w, http.StatusOK, answer{ID: old.CUST_NO, Frozen: naive(old).Frozen,
			AmountYuan: old.AMT, ServedBy: "old", Drift: drift})
	}
}

func lint(dir string) int {
	findings := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		b, _ := os.ReadFile(path)
		for i, line := range strings.Split(string(b), "\n") {
			for _, word := range []string{"STAT", "AMT_UNIT", "CUST_NO"} {
				if strings.Contains(line, word) {
					fmt.Printf("%s:%d: 命中旧字段 %s\n", path, i+1, word)
					findings++
				}
			}
		}
		return nil
	})
	verdict := "PASS"
	if findings > 0 {
		verdict = "FAIL"
	}
	fmt.Printf("findings=%d verdict=%s\n", findings, verdict)
	if findings > 0 {
		return 1
	}
	return 0
}

func main() {
	mode := flag.String("mode", "gateway", "legacy|new|gateway|lint|check")
	addr := flag.String("addr", "127.0.0.1:38087", "本进程监听地址")
	legacyAddr := flag.String("legacy", "127.0.0.1:38085", "旧系统地址")
	newAddr := flag.String("new", "127.0.0.1:38086", "新系统地址")
	config := flag.String("config", "route.json", "路由配置文件")
	dir := flag.String("dir", "", "lint 扫描目录")
	flag.Parse()

	switch *mode {
	case "legacy":
		fmt.Println("legacy listening on", *addr)
		_ = http.ListenAndServe(*addr, http.HandlerFunc(legacyHandler))
	case "new":
		fmt.Println("new listening on", *addr)
		_ = http.ListenAndServe(*addr, http.HandlerFunc(newHandler))
	case "gateway":
		fmt.Println("gateway listening on", *addr)
		_ = http.ListenAndServe(*addr, gatewayHandler(*legacyAddr, *newAddr, *config))
	case "lint":
		if *dir == "" {
			fmt.Println("lint 需要 -dir 参数")
			os.Exit(2)
		}
		os.Exit(lint(*dir))
	case "check":
		cfg, err := loadConfig(*config)
		if err != nil {
			fmt.Println("配置检查失败:", err)
			os.Exit(2)
		}
		fmt.Printf("config=%s route=%s dry_run=%t verdict=OK\n", *config, cfg.Route, cfg.DryRun)
	default:
		fmt.Println("未知 mode:", *mode)
		os.Exit(2)
	}
}
