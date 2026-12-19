// 生产版规则引擎：expr-lang/expr 编译表达式 + 不可变规则集快照 + 热更新/影子/回滚 + 决策日志。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// 编译期环境：字段名与类型固定；请求里缺字段时表达式求值会报错，走 on_error 兜底动作。
var env = map[string]any{
	"amount": 0, "new_device": false, "is_black": false, "is_white": false,
	"cnt_1h": 0, "amt_1h": 0, "foreign_ip": false, "night": false,
	"age_days": 0, "score": 0.0,
}

var allowedActions = map[string]bool{"pass": true, "reject": true, "verify": true}

type Rule struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Priority int    `json:"priority"`
	When     string `json:"when"`
	Action   string `json:"action"`
}

type RuleSet struct {
	Version string `json:"version"`
	OnError string `json:"on_error"`
	Rules   []Rule `json:"rules"`
}

type compiledRule struct {
	Rule
	program *vm.Program
}

type snapshot struct {
	version string
	onError string
	rules   []compiledRule
}

// load 把一份规则文件变成不可变快照；任何一步不合法都整份拒绝，绝不加载半套规则。
func load(path string) (*snapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rs RuleSet
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, fmt.Errorf("解析规则集: %w", err)
	}
	if rs.Version == "" {
		return nil, fmt.Errorf("缺少 version")
	}
	if rs.OnError == "" {
		rs.OnError = "reject" // 默认 fail-closed：不确定就拒绝
	}
	if !allowedActions[rs.OnError] {
		return nil, fmt.Errorf("非法 on_error: %q", rs.OnError)
	}
	if len(rs.Rules) == 0 {
		return nil, fmt.Errorf("规则集为空")
	}
	sort.Slice(rs.Rules, func(i, j int) bool { return rs.Rules[i].Priority < rs.Rules[j].Priority })
	seenID := map[string]bool{}
	seenPriority := map[int]string{}
	snap := &snapshot{version: rs.Version, onError: rs.OnError}
	for _, r := range rs.Rules {
		switch {
		case r.ID == "" || r.When == "":
			return nil, fmt.Errorf("规则 %q 缺少 id 或 when", r.ID)
		case seenID[r.ID]:
			return nil, fmt.Errorf("规则 id 重复: %s", r.ID)
		case !allowedActions[r.Action]:
			return nil, fmt.Errorf("规则 %s 动作非法: %q", r.ID, r.Action)
		}
		if other, ok := seenPriority[r.Priority]; ok {
			return nil, fmt.Errorf("优先级 %d 重复: %s 与 %s", r.Priority, other, r.ID)
		}
		seenID[r.ID] = true
		seenPriority[r.Priority] = r.ID
		program, err := expr.Compile(r.When, expr.Env(env), expr.AsBool())
		if err != nil {
			return nil, fmt.Errorf("规则 %s 表达式编译失败: %w", r.ID, err)
		}
		snap.rules = append(snap.rules, compiledRule{Rule: r, program: program})
	}
	return snap, nil
}

// evaluate 顺序匹配 + 命中短路，返回动作与命中规则 id；求值出错时把错误交回调用方。
func evaluate(s *snapshot, req map[string]any) (action, hitRule string, err error) {
	for _, r := range s.rules {
		out, err := expr.Run(r.program, req)
		if err != nil {
			return "", "", fmt.Errorf("规则 %s: %w", r.ID, err)
		}
		if out.(bool) {
			return r.Action, r.ID, nil
		}
	}
	return "pass", "", nil
}

type engine struct {
	mu      sync.Mutex
	active  *snapshot
	prev    *snapshot
	shadow  *snapshot
	logMu   sync.Mutex
	logFile *os.File
	seq     atomic.Int64
	now     func() time.Time
}

type shadowResult struct {
	Version string `json:"version"`
	Action  string `json:"action"`
	HitRule string `json:"hit_rule,omitempty"`
	Error   string `json:"error,omitempty"`
}

type decision struct {
	RequestID string         `json:"request_id"`
	Time      string         `json:"ts"`
	Version   string         `json:"ruleset_version"`
	Action    string         `json:"action"`
	HitRule   string         `json:"hit_rule,omitempty"`
	Error     string         `json:"error,omitempty"`
	Features  map[string]any `json:"features,omitempty"`
	Shadow    *shadowResult  `json:"shadow,omitempty"`
}

func (e *engine) decide(req map[string]any) decision {
	e.mu.Lock()
	cur, sh := e.active, e.shadow
	e.mu.Unlock()

	action, hit, err := evaluate(cur, req)
	d := decision{
		RequestID: fmt.Sprintf("req-%d", e.seq.Add(1)),
		Time:      e.now().UTC().Format(time.RFC3339),
		Version:   cur.version,
		Action:    action,
		HitRule:   hit,
		Features:  req,
	}
	if err != nil {
		d.Action = cur.onError // 求值出错：按规则集约定的兜底动作，不放行不确定请求
		d.HitRule = "ERR"
		d.Error = err.Error()
	}
	if sh != nil {
		sAction, sHit, sErr := evaluate(sh, req)
		sr := &shadowResult{Version: sh.version, Action: sAction, HitRule: sHit}
		if sErr != nil {
			sr.Action, sr.HitRule, sr.Error = sh.onError, "ERR", sErr.Error()
		}
		d.Shadow = sr
	}
	e.logMu.Lock()
	enc := json.NewEncoder(e.logFile)
	enc.SetEscapeHTML(false)
	enc.Encode(d) // 决策日志：请求号、版本、动作、命中规则、关键特征一站式落盘
	e.logMu.Unlock()
	return d
}

func (e *engine) status() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]any{"active": e.active.version}
	if e.prev != nil {
		out["previous"] = e.prev.version
	}
	if e.shadow != nil {
		out["shadow"] = e.shadow.version
	}
	return out
}

func (e *engine) reload(path string) error {
	snap, err := load(path)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.prev, e.active = e.active, snap
	return nil
}

func (e *engine) rollback() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.prev == nil {
		return fmt.Errorf("没有上一版可回滚")
	}
	e.active, e.prev = e.prev, e.active
	return nil
}

func (e *engine) setShadow(path string) error {
	if path == "" {
		e.mu.Lock()
		e.shadow = nil
		e.mu.Unlock()
		return nil
	}
	snap, err := load(path)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.shadow = snap
	e.mu.Unlock()
	return nil
}

// parseRequest 只把请求里真实出现的字段放进 map；缺字段不会补默认值，交给兜底策略处理。
func parseRequest(r *http.Request) map[string]any {
	q := r.URL.Query()
	req := map[string]any{}
	for _, k := range []string{"amount", "cnt_1h", "amt_1h", "age_days"} {
		if q.Get(k) == "" {
			continue
		}
		if v, err := strconv.Atoi(q.Get(k)); err == nil {
			req[k] = v
		}
	}
	if q.Get("score") != "" {
		if v, err := strconv.ParseFloat(q.Get("score"), 64); err == nil {
			req["score"] = v
		}
	}
	for _, k := range []string{"new_device", "is_black", "is_white", "foreign_ip", "night"} {
		if q.Get(k) != "" {
			req[k] = q.Get(k) == "true"
		}
	}
	return req
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func main() {
	rulesPath := flag.String("rules", "rulesets/v1.json", "启动时加载的规则集文件")
	shadowPath := flag.String("shadow", "", "影子规则集文件（只记录不生效）")
	logPath := flag.String("log", "decisions.jsonl", "决策日志文件")
	addr := flag.String("addr", "127.0.0.1:18082", "监听地址")
	flag.Parse()

	first, err := load(*rulesPath)
	if err != nil {
		log.Fatalf("启动失败，规则集不合法: %v", err) // 加载失败拒绝启动，不带着半套规则对外服务
	}
	logFile, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	defer logFile.Close()
	e := &engine{active: first, logFile: logFile, now: time.Now}
	if *shadowPath != "" {
		if err := e.setShadow(*shadowPath); err != nil {
			log.Fatalf("影子规则集不合法: %v", err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("/decide", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, e.decide(parseRequest(r)))
	})
	mux.HandleFunc("/admin/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, e.status())
	})
	mux.HandleFunc("/admin/reload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
			return
		}
		if err := e.reload(r.URL.Query().Get("file")); err != nil {
			// 拒绝新版本，旧快照原样保留
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "active": e.status()["active"].(string)})
			return
		}
		writeJSON(w, http.StatusOK, e.status())
	})
	mux.HandleFunc("/admin/rollback", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
			return
		}
		if err := e.rollback(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, e.status())
	})
	mux.HandleFunc("/admin/shadow", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
			return
		}
		if err := e.setShadow(r.URL.Query().Get("file")); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, e.status())
	})
	fmt.Printf("规则引擎已启动: addr=%s ruleset=%s rules=%d\n", *addr, first.version, len(first.rules))
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
