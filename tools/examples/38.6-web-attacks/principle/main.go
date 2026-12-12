// 38.6 原理版：六类攻击各跑一次，全部只用 Go 标准库。
// 跑法：cd tools/examples/38.6-web-attacks && GO111MODULE=off go run ./principle
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net"
	"net/url"
	"strings"
	"time"
)

var allowHosts = []string{"api.partner.com", "cdn.partner.com"}

// 注入：SQL 文本和参数分开，输入就进不了语法树。
func sqlDemo(payload string) (string, string) {
	naive := "SELECT * FROM users WHERE name='" + payload + "'"
	safe := "SELECT * FROM users WHERE name = ?   args=[\"" + payload + "\"]"
	return naive, safe
}

// XSS：HTML 文本位置做实体编码；URL 位置还要看协议本身是不是代码。
func xssDemo(payload string) (string, string) {
	return "<div>" + payload + "</div>", "<div>" + html.EscapeString(payload) + "</div>"
}

func safeScheme(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https" || u.Scheme == ""
}

// SSRF：解析成 IP 后判断网段；域名必须按标签边界匹配白名单。
func safeURL(raw string) (bool, string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false, "只允许 http/https"
	}
	if u.User != nil {
		return false, "含 userinfo，字符串里的域名不是真目标"
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
			return false, "目标是内网/环回/链路本地地址"
		}
		return false, "禁止直连 IP，只允许域名白名单"
	}
	for _, h := range allowHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true, "白名单命中"
		}
	}
	return false, "域名不在白名单"
}

// CSRF：Origin 决定“请求从哪来”，双提交 token 决定“浏览器里确实有这个随机值”。
func csrfDemo(origin, cookieToken, formToken string) (bool, string) {
	if origin != "https://app.example.com" {
		return false, "Origin 不在白名单"
	}
	if cookieToken == "" || cookieToken != formToken {
		return false, "双提交 token 不一致"
	}
	return true, "放行"
}

type order struct {
	ID     string
	UserID string
}

// 越权：把归属写进条件，而不是先查出来再 if。
func idorDemo(sessionUser string, o order) (bool, string) {
	if sessionUser != o.UserID {
		return false, "订单不属于当前用户"
	}
	return true, "放行"
}

// 重放：签名只证明消息合法，nonce 才证明它是第一次来。
func sign(secret, ts, nonce, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "|" + nonce + "|" + body))
	return hex.EncodeToString(m.Sum(nil))
}

func replayDemo(secret, ts, nonce, body, sig string, seen map[string]bool, now time.Time) (bool, string) {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return false, "时间戳格式错误"
	}
	d := now.Sub(t)
	if d > 5*time.Minute || d < -5*time.Minute {
		return false, "时间戳超出 ±5 分钟窗口"
	}
	if !hmac.Equal([]byte(sig), []byte(sign(secret, ts, nonce, body))) {
		return false, "签名不匹配"
	}
	if seen[nonce] {
		return false, "nonce 已用过（重放）"
	}
	seen[nonce] = true
	return true, "放行"
}

func main() {
	fmt.Println("① 注入")
	naive, safe := sqlDemo("' OR '1'='1")
	fmt.Printf("  拼接：%s\n  参数化：%s\n", naive, safe)

	fmt.Println("\n② XSS")
	raw, escaped := xssDemo(`<script>alert(1)</script>`)
	fmt.Printf("  未编码：%s\n  已编码：%s\n", raw, escaped)
	fmt.Printf("  javascript: 协议可放行？%v（实体编码救不了）\n", safeScheme("javascript:alert(1)"))

	fmt.Println("\n③ CSRF")
	for _, c := range []struct{ origin, cookie, form string }{
		{"https://evil.com", "t1", "t1"},
		{"https://app.example.com", "t1", "t2"},
		{"https://app.example.com", "t1", "t1"},
	} {
		ok, why := csrfDemo(c.origin, c.cookie, c.form)
		fmt.Printf("  Origin=%-28s cookie=%s form=%s → %-5v %s\n", c.origin, c.cookie, c.form, ok, why)
	}

	fmt.Println("\n④ SSRF")
	for _, u := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:6379/",
		"http://evil.com@10.0.0.5/admin",
		"https://api.partner.com/v1/orders",
		"https://api.partner.com.evil.cn/v1",
	} {
		ok, why := safeURL(u)
		fmt.Printf("  %-46s → %-5v %s\n", u, ok, why)
	}

	fmt.Println("\n⑤ 越权")
	o := order{"A1001", "user-42"}
	for _, u := range []string{"user-42", "user-99"} {
		ok, why := idorDemo(u, o)
		fmt.Printf("  当前用户=%-8s 订单归属=%s → %-5v %s\n", u, o.UserID, ok, why)
	}

	fmt.Println("\n⑥ 重放")
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	secret, body, ts, nonce := "k-123", `{"amount":100}`, now.Format(time.RFC3339), "n-001"
	sig := sign(secret, ts, nonce, body)
	seen := map[string]bool{}
	ok, why := replayDemo(secret, ts, nonce, body, sig, seen, now)
	fmt.Printf("  第一次请求     → %-5v %s\n", ok, why)
	ok, why = replayDemo(secret, ts, nonce, body, sig, seen, now.Add(time.Second))
	fmt.Printf("  原样重放       → %-5v %s\n", ok, why)
	sig2 := sign(secret, ts, "n-002", body)
	ok, why = replayDemo(secret, ts, "n-002", body, sig2, seen, now.Add(10*time.Minute))
	fmt.Printf("  10 分钟后重签  → %-5v %s\n", ok, why)
}
