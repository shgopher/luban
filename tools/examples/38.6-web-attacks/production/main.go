// 38.6 生产版：真实 net/http 服务 + curl 失败路径。
// 跑法：cd tools/examples/38.6-web-attacks && GO111MODULE=off go run ./production
// 可退：ATTACK_DEMO_MODE=observe GO111MODULE=off go run ./production
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	addr       = "127.0.0.1:18086"
	origin     = "https://app.example.com"
	secret     = "k-123" // 演示密钥；生产必须放密钥管理服务，不进代码库
	orderOwner = "u-42"
)

var (
	mode       = os.Getenv("ATTACK_DEMO_MODE") // block（默认）或 observe
	seenNonce  = map[string]bool{}             // 演示用内存；生产需 Redis + TTL
	allowHosts = []string{"api.partner.com", "cdn.partner.com"}
)

func reply(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintln(w, body)
}

// block 模式拒绝，observe 模式只告警：这是可退开关，不是长期方案。
func deny(w http.ResponseWriter, status int, reason string) {
	if mode == "observe" {
		reply(w, 200, "WARN(observe) "+reason)
		return
	}
	reply(w, status, "DENY "+reason)
}

func safeURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
			return false
		}
		return false // 白名单只收域名，不收裸 IP
	}
	for _, h := range allowHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func sign(ts, nonce, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "|" + nonce + "|" + body))
	return hex.EncodeToString(m.Sum(nil))
}

func main() {
	if mode != "" && mode != "observe" && mode != "block" {
		log.Fatal("ATTACK_DEMO_MODE 只能是 block 或 observe")
	}
	if mode == "" {
		mode = "block"
	}
	log.Printf("38.6 demo listening on http://%s mode=%s", addr, mode)

	// XSS：数据出现在 HTML 文本位置，输出时按位置编码。
	http.HandleFunc("/comment", func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("text")
		reply(w, 200, "comment="+html.EscapeString(raw))
	})

	// CSRF：写操作先看 Origin，再比对 cookie 与表单里的同一随机值。
	http.HandleFunc("/transfer", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			reply(w, 405, "POST only")
			return
		}
		if r.Header.Get("Origin") != origin {
			deny(w, 403, "Origin 不在白名单")
			return
		}
		cookie, err := r.Cookie("csrf")
		if err != nil || cookie.Value == "" || cookie.Value != r.FormValue("csrf") {
			deny(w, 403, "CSRF 双提交 token 不一致")
			return
		}
		reply(w, 200, "OK 转账请求已受理")
	})

	// SSRF：出网目标先解析后判断；示例不真实出网，只回答是否放行。
	http.HandleFunc("/fetch", func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("url")
		if !safeURL(raw) {
			deny(w, 403, "目标不在出网白名单")
			return
		}
		reply(w, 200, "ALLOW "+raw+"（演示未真实出网）")
	})

	// 越权：归属写进查询条件；先查出来再 if，在列表/导出接口很容易漏。
	http.HandleFunc("/orders/1", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("user")
		if user != orderOwner {
			deny(w, 403, "订单 A1001 不属于 "+user)
			return
		}
		reply(w, 200, "OK order=A1001 owner="+orderOwner)
	})

	// 重放：时间戳挡旧请求，nonce 挡同一请求的第二次。
	http.HandleFunc("/pay", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			reply(w, 405, "POST only")
			return
		}
		ts := r.Header.Get("X-Ts")
		nonce := r.Header.Get("X-Nonce")
		sig := r.Header.Get("X-Sign")
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			deny(w, 403, "时间戳格式错误")
			return
		}
		d := time.Since(t)
		if d > 5*time.Minute || d < -5*time.Minute {
			deny(w, 403, "时间戳超出 ±5 分钟窗口")
			return
		}
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		body := string(buf[:n])
		if !hmac.Equal([]byte(sig), []byte(sign(ts, nonce, body))) {
			deny(w, 403, "签名不匹配")
			return
		}
		if seenNonce[nonce] {
			deny(w, 409, "nonce 已用过（重放）")
			return
		}
		seenNonce[nonce] = true
		reply(w, 200, "OK 支付请求已受理 nonce="+nonce)
	})

	// 测试夹具：只打印一组可直接 curl 的请求头，不参与任何鉴权判断。
	http.HandleFunc("/pay-demo", func(w http.ResponseWriter, r *http.Request) {
		ts := time.Now().UTC().Format(time.RFC3339)
		nonce := "n-" + ts[11:19]
		body := `{"amount":100}`
		reply(w, 200, fmt.Sprintf("X-Ts: %s\nX-Nonce: %s\nX-Sign: %s\nbody: %s",
			ts, nonce, sign(ts, nonce, body), body))
	})

	log.Fatal(http.ListenAndServe(addr, nil))
}
