// 生产版演示：上游用 net/http 提供一份带版本的公开契约（OHS+PL），
// 下游用 ACL 按响应头里的版本翻译；dry-run / 切回 v1 是可退操作。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Money struct {
	Cents    int64  `json:"cents"`
	Currency string `json:"currency"`
}

type Account struct {
	ID      string `json:"id"`
	Balance Money  `json:"balance"`
}

func (a *Account) Charge(m Money) (Money, error) {
	if m.Currency != a.Balance.Currency {
		return Money{}, errors.New("币种不一致")
	}
	if a.Balance.Cents < m.Cents {
		return Money{}, errors.New("余额不足")
	}
	a.Balance.Cents -= m.Cents
	return a.Balance, nil
}

// 上游公开契约：GET /account?id=... ，响应头 X-PL-Version 声明版本
func handler(schema string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		w.Header().Set("X-PL-Version", schema)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch id {
		case "A-1":
			if schema == "v1" {
				fmt.Fprint(w, `{"id":"A-1","balance":"1,234.50","currency":"CNY"}`)
			} else {
				fmt.Fprint(w, `{"id":"A-1","balance_cents":123450,"currency":"CNY"}`)
			}
		case "A-3":
			fmt.Fprint(w, `{"id":"A-3","balance":"1.234","currency":"CNY"}`)
		case "A-9":
			if schema == "v1" {
				fmt.Fprint(w, `{"id":"A-9","balance":"1.00","currency":"USD"}`)
			} else {
				fmt.Fprint(w, `{"id":"A-9","balance_cents":100,"currency":"USD"}`)
			}
		case "A-7":
			if schema == "v1" {
				fmt.Fprint(w, `{"id":"A-7","balance":"-0.50","currency":"CNY"}`)
			} else {
				fmt.Fprint(w, `{"id":"A-7","balance_cents":-50,"currency":"CNY"}`)
			}
		default:
			http.Error(w, `{"error":"unknown id"}`, http.StatusNotFound)
		}
	}
}

// ACL：只认版本 + 契约字段，不把上游 struct 带进领域
func translate(version string, body []byte) (Account, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return Account{}, fmt.Errorf("契约解析失败: %w", err)
	}
	id, _ := raw["id"].(string)
	currency, _ := raw["currency"].(string)
	var cents int64
	switch version {
	case "v1":
		s, _ := raw["balance"].(string)
		c, err := parseYuanToCents(s)
		if err != nil {
			return Account{}, fmt.Errorf("acl(v1): %q: %w", s, err)
		}
		cents = c
	case "v2":
		n, ok := raw["balance_cents"].(float64)
		if !ok {
			return Account{}, errors.New("acl(v2): 缺 balance_cents")
		}
		if n < 0 {
			return Account{}, errors.New("acl(v2): 余额为负")
		}
		cents = int64(n)
	default:
		return Account{}, fmt.Errorf("未知契约版本 %q", version)
	}
	if currency != "CNY" {
		return Account{}, fmt.Errorf("acl: 不支持的币种 %q", currency)
	}
	return Account{ID: id, Balance: Money{Cents: cents, Currency: currency}}, nil
}

func parseYuanToCents(s string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	yuan, frac, _ := strings.Cut(s, ".")
	if frac == "" {
		frac = "00"
	}
	if len(frac) > 2 {
		return 0, errors.New("精度超过 2 位小数")
	}
	for len(frac) < 2 {
		frac += "0"
	}
	y, err := strconv.ParseInt(yuan, 10, 64)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, err
	}
	cents := y*100 + f
	if neg {
		cents = -cents
	}
	return cents, nil
}

func call(base, id string) {
	resp, err := http.Get(base + "/account?id=" + id)
	if err != nil {
		fmt.Printf("%s -> HTTP 失败: %v\n", id, err)
		return
	}
	defer resp.Body.Close()
	body := make([]byte, 4096)
	n, _ := resp.Body.Read(body)
	version := resp.Header.Get("X-PL-Version")
	fmt.Printf("%s -> HTTP %d, X-PL-Version=%s, body=%s\n", id, resp.StatusCode, version, strings.TrimSpace(string(body[:n])))
	if resp.StatusCode != http.StatusOK {
		return
	}
	acc, err := translate(version, body[:n])
	if err != nil {
		fmt.Printf("   ACL 拒绝: %v\n", err)
		return
	}
	fmt.Printf("   ACL 输出: id=%s, %d 分 %s\n", acc.ID, acc.Balance.Cents, acc.Balance.Currency)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18081", "上游监听地址")
	schema := flag.String("schema", "v2", "上游契约版本 v1|v2")
	dryRun := flag.Bool("dry-run", false, "只翻译，不调用 Charge")
	flag.Parse()

	srv := &http.Server{Addr: *addr, Handler: handler(*schema)}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, "上游启动失败:", err)
		}
	}()
	time.Sleep(120 * time.Millisecond)
	base := "http://" + *addr
	fmt.Printf("=== OHS+PL 上游已启动：%s，契约版本 %s ===\n", base, *schema)

	for _, id := range []string{"A-1", "A-3", "A-9", "A-7", "A-404"} {
		call(base, id)
	}

	if *dryRun {
		fmt.Println("dry-run：只翻译，不进入 Charge；可回滚空间 = 领域余额未变")
	} else {
		acc, _ := translate(*schema, []byte(`{"id":"A-1","balance_cents":123450,"currency":"CNY"}`))
		if *schema == "v1" {
			acc, _ = translate(*schema, []byte(`{"id":"A-1","balance":"1,234.50","currency":"CNY"}`))
		}
		left, err := acc.Charge(Money{Cents: 9999, Currency: "CNY"})
		fmt.Printf("Charge(99.99) -> 余额 %d 分, err=%v\n", left.Cents, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	fmt.Println("上游已关闭：go run . -schema v1 可切回旧契约（领域代码不变）")
}
