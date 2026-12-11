// 认证服务：只回答「你是谁」和「你被授权了哪些 scope」，不碰任何业务资源。
// 网关用 auth_request 子请求调它：200 时把身份写进 header，401 时整条请求被拒。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var secret = []byte("luban-47.4-demo-secret")
var calls atomic.Int64 // 这台认证服务一共被调了多少次：用来证明「每跳都内省」的成本

type claims struct {
	Sub   string `json:"sub"`
	Scope string `json:"scope"`
	Exp   int64  `json:"exp"`
}

func esc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func sign(c claims) string {
	body, _ := json.Marshal(c)
	head := esc([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pay := esc(body)
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(head + "." + pay))
	return head + "." + pay + "." + esc(m.Sum(nil))
}

// verify 只用标准库做 HS256 验签：签名不对、格式不对、过期，都返回错。
func verify(tok string) (claims, error) {
	var c claims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return c, fmt.Errorf("malformed token")
	}
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, m.Sum(nil)) {
		return c, fmt.Errorf("bad signature")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return c, err
	}
	if time.Now().Unix() > c.Exp {
		return c, fmt.Errorf("token expired")
	}
	return c, nil
}

// /verify 是网关 auth_request 要调的判定点。
//   mode=slow&d=2 → 模拟认证服务被下游拖慢
//   mode=500      → 模拟认证服务自身故障
func verifyHandler(w http.ResponseWriter, r *http.Request) {
	n := calls.Add(1)
	q := r.URL.Query()
	switch q.Get("mode") {
	case "slow":
		d, _ := strconv.Atoi(q.Get("d"))
		time.Sleep(time.Duration(d) * time.Second)
	case "500":
		http.Error(w, "auth backend down", http.StatusInternalServerError)
		log.Printf("verify #%d -> 500 (injected)", n)
		return
	}

	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	c, err := verify(tok)
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		http.Error(w, "unauthorized: "+err.Error(), http.StatusUnauthorized)
		log.Printf("verify #%d -> 401 (%v)", n, err)
		return
	}
	// 只有验签通过后，身份才由这一层写进响应头；网关再把它翻译成内部 header。
	w.Header().Set("X-User-Id", c.Sub)
	w.Header().Set("X-User-Scope", c.Scope)
	w.WriteHeader(http.StatusOK)
	log.Printf("verify #%d -> 200 sub=%s scope=%s", n, c.Sub, c.Scope)
}

// /sign 只为演示造令牌用；真实系统里这个角色由登录 / 授权服务器承担。
func signHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ttl, _ := strconv.Atoi(q.Get("ttl"))
	if ttl == 0 {
		ttl = 900
	}
	fmt.Fprint(w, sign(claims{
		Sub:   q.Get("u"),
		Scope: q.Get("scope"),
		Exp:   time.Now().Unix() + int64(ttl),
	}))
}

func main() {
	http.HandleFunc("/verify", verifyHandler)
	http.HandleFunc("/sign", signHandler)
	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "verify_calls=%d\n", calls.Load())
	})
	log.Println("auth service on :8181")
	log.Fatal(http.ListenAndServe(":8181", nil))
}
