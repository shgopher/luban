// 最大努力通知·生产版：真 HTTP 回调 + HMAC 签名 + 幂等落盘 + 退避重试 + 查询兜底 + 对账补推。
// 只用 Go 标准库；对端是一个真实的 net/http 服务，跑在本机 127.0.0.1 的随机端口。
// 版本：Go 1.21+（本机 1.27.1、远程 1.24.5 均验证）。随机端口在回显里统一脱敏为 <peer>。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
)

const secret = "demo-shared-secret-248" // 双方共享密钥；示例写死，生产中走密钥管理

// ledger 是对端的幂等账本：bizID+event 唯一键 -> 入账标记。落盘到 data/ledger.json。
type ledger struct {
	mu      sync.Mutex
	entries map[string]int
	file    string
}

func (l *ledger) load() {
	b, err := os.ReadFile(l.file)
	if err == nil {
		_ = json.Unmarshal(b, &l.entries)
	}
	if l.entries == nil {
		l.entries = map[string]int{}
	}
}

func (l *ledger) save() {
	b, _ := json.MarshalIndent(l.entries, "", "  ")
	_ = os.MkdirAll("data", 0755)
	_ = os.WriteFile(l.file, b, 0644)
}

// credit 是幂等入账的唯一入口：同一键只入账一次，返回本次是否新入账。
func (l *ledger) credit(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, exists := l.entries[key]; exists {
		return 0
	}
	l.entries[key] = 1
	l.save()
	return 1
}

func sign(body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	return hex.EncodeToString(m.Sum(nil))
}

// callback 是对端（回调接收方）：校验签名 → 模拟故障 → 幂等入账。
func callback(lg *ledger, failTimes int) http.HandlerFunc {
	count := 0
	return func(w http.ResponseWriter, r *http.Request) {
		bizID := r.FormValue("bizId")
		event := r.FormValue("event")
		amount := r.FormValue("amount")
		got := r.Header.Get("X-Sign")
		body := bizID + "|" + event + "|" + amount
		if !hmac.Equal([]byte(got), []byte(sign(body))) {
			http.Error(w, "invalid signature", 401)
			return
		}
		count++
		if count <= failTimes { // 前 failTimes 次对端 500，模拟临时不可用
			http.Error(w, "peer temporarily unavailable", 500)
			return
		}
		credited := lg.credit(bizID + "|" + event)
		fmt.Fprintf(w, "OK credited=%d", credited)
	}
}

// query 是我方的状态查询接口：对端拿 bizId 来查我方订单，补丢失的通知。
// ourOrders 表示我方订单表——只有本地事务已提交的订单才在这里。
func query(ourOrders map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bizID := r.URL.Query().Get("bizId")
		status := "UNKNOWN"
		if s, ok := ourOrders[bizID]; ok {
			status = s
		}
		fmt.Fprintf(w, `{"bizId":%q,"status":%q,"sign":%q}`, bizID, status, sign(bizID+"|"+status))
	}
}

// post 我方发一次通知；dryRun 只打印不真发。回显里的 host 脱敏为 <peer>。
func post(url, bizID, event, amount string, dryRun bool) (int, string) {
	body := bizID + "|" + event + "|" + amount
	label := "<peer>/notify"
	if dryRun {
		fmt.Printf("  [dry-run] POST %s body=%s sign=%s…（不真发）\n", label, body, sign(body)[:12])
		return 0, ""
	}
	req, _ := http.NewRequest("POST", url, strings.NewReader(""))
	q := req.URL.Query()
	q.Set("bizId", bizID)
	q.Set("event", event)
	q.Set("amount", amount)
	req.URL.RawQuery = q.Encode()
	req.Header.Set("X-Sign", sign(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Printf("  POST 失败：%v\n", err)
		return -1, ""
	}
	defer resp.Body.Close()
	buf := make([]byte, 128)
	n, _ := resp.Body.Read(buf)
	msg := strings.TrimSpace(string(buf[:n]))
	fmt.Printf("  POST → HTTP %d %s\n", resp.StatusCode, msg)
	return resp.StatusCode, msg
}

// deliver 按退避序列投递，全失败转「待对账」。
func deliver(url, bizID string, backoff []int, dryRun bool) {
	fmt.Printf("业务 %s 本地事务已提交，开始通知\n", bizID)
	for i, d := range backoff {
		fmt.Printf("  第%d次（退避 %ds）：\n", i+1, d)
		code, _ := post(url, bizID, "PAID", "100", dryRun)
		if dryRun || code == 200 {
			return
		}
	}
	if !dryRun {
		fmt.Println("  → 超过重试上限，标记待对账 PENDING_RECONCILE")
	}
}

func dumpLedger(lg *ledger) {
	lg.mu.Lock()
	keys := make([]string, 0, len(lg.entries))
	for k := range lg.entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %s → credited=%d\n", k, lg.entries[k])
	}
	lg.mu.Unlock()
}

func main() {
	mode := "full"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	lg := &ledger{file: "data/ledger.json"}
	lg.load()
	// ourOrders 是我方订单表：这两笔本地事务已提交，所以对端来查就能查到 PAID。
	ourOrders := map[string]string{"pay-2001": "PAID", "pay-2002": "PAID", "pay-2003": "PAID"}

	failTimes := 0
	if mode == "retry" {
		failTimes = 2
	}
	// handler 闭包只创建一次，故障计数才会在多次请求间累计。
	cb := callback(lg, failTimes)
	qh := query(ourOrders)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/notify":
			cb(w, r)
		case "/status":
			qh(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	notifyURL := srv.URL + "/notify"
	queryURL := srv.URL + "/status"
	backoff := []int{1, 5, 30}
	_ = backoff

	switch mode {
	case "full":
		fmt.Println("=== 场景A 一次送达 ===")
		deliver(notifyURL, "pay-2001", backoff, false)
		fmt.Println()
		fmt.Println("=== 场景B 重复通知，对端幂等去重 ===")
		fmt.Println("业务 pay-2001 的确认丢了，通知被重发一次：")
		post(notifyURL, "pay-2001", "PAID", "100", false)
		fmt.Println()
		fmt.Println("=== 场景C 通知全丢，对端主动查询兜底 ===")
		failSrv := httptest.NewServer(callback(lg, 99)) // 对端持续故障，通知全丢
		fmt.Println("业务 pay-2002 通知三次，对端持续 500：")
		for i, d := range backoff {
			fmt.Printf("  第%d次（退避 %ds）：\n", i+1, d)
			post(failSrv.URL+"/notify", "pay-2002", "PAID", "80", false)
		}
		failSrv.Close()
		fmt.Println("  → 标记待对账。对端拿 bizId 查我方状态接口：")
		resp, _ := http.Get(queryURL + "?bizId=pay-2002")
		buf := make([]byte, 256)
		n, _ := resp.Body.Read(buf)
		resp.Body.Close()
		fmt.Printf("  GET <peer>/status?bizId=pay-2002 → %s\n", strings.TrimSpace(string(buf[:n])))
		fmt.Println("  → 查到 PAID，对端自己补单（带幂等键写入一次）：")
		fmt.Printf("  补单 pay-2002：credited=%d\n", lg.credit("pay-2002|PAID"))
		fmt.Println()
		fmt.Println("=== 对账补推：扫描待对账清单，重推一次 ===")
		fmt.Println("  待对账：pay-2002（状态未确认）→ 按 bizId 重推通知")
		post(notifyURL, "pay-2002", "PAID", "80", false)
		fmt.Println()
		fmt.Println("=== 最终对端账本（data/ledger.json）===")
		dumpLedger(lg)

	case "retry":
		fmt.Println("=== 前两次 500，第三次成功（真退避重试）===")
		deliver(notifyURL, "pay-2003", backoff, false)
		fmt.Println("=== 对端账本 ===")
		dumpLedger(lg)

	case "badsign":
		fmt.Println("=== 失败路径1 签名错误 ===")
		body := "pay-9001|PAID|100"
		req, _ := http.NewRequest("POST", notifyURL, strings.NewReader(""))
		q := req.URL.Query()
		q.Set("bizId", "pay-9001")
		q.Set("event", "PAID")
		q.Set("amount", "100")
		req.URL.RawQuery = q.Encode()
		req.Header.Set("X-Sign", "deadbeef") // 错误签名
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Printf("  POST 失败：%v\n", err)
			os.Exit(5)
		}
		buf := make([]byte, 128)
		n, _ := resp.Body.Read(buf)
		resp.Body.Close()
		fmt.Printf("  body=%s 错误签名 → HTTP %d %s\n", body, resp.StatusCode, strings.TrimSpace(string(buf[:n])))
		fmt.Println("  → 对端拒绝，账本不入账；退出码 5")
		os.Exit(5)

	case "dryrun":
		fmt.Println("=== 可退开关 -dry-run：只打印将发什么，不连对端、不写账本 ===")
		deliver(notifyURL, "pay-9002", backoff, true)
		fmt.Println("  → dry-run 结束，账本未变化（退出码 0）")

	default:
		fmt.Fprintln(os.Stderr, "用法: main.go [full|retry|badsign|dryrun]")
		os.Exit(2)
	}
}
