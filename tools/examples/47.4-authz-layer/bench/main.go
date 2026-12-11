// 原理版：一次「身份校验」到底多贵？
//
// 三个候选方案，在同一台机器上各测一遍：
//
//	① JWT 本地验签（HS256 对称 / ES256 非对称）—— 验签在入口本地做，不产生网络调用
//	② 远程内省（token introspection）—— 每个请求一次 RTT，鉴权服务被全站流量打
//	③ 内省 + 缓存 —— 命中时内存查表，未命中才回源
//
// 只用标准库，不依赖任何真实组件：go run ./bench 就能跑。
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

type claims struct {
	Sub   string `json:"sub"`
	Scope string `json:"scope"`
	Exp   int64  `json:"exp"`
}

func esc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// ── HS256：网关与认证服务共享一个密钥，验签只做一次 HMAC ──────────────────
func hsSign(key []byte, c claims) string {
	body, _ := json.Marshal(c)
	h, p := esc([]byte(`{"alg":"HS256","typ":"JWT"}`)), esc(body)
	m := hmac.New(sha256.New, key)
	m.Write([]byte(h + "." + p))
	return h + "." + p + "." + esc(m.Sum(nil))
}

func hsVerify(key []byte, tok string) (claims, bool) {
	var c claims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return c, false
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, m.Sum(nil)) {
		return c, false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(body, &c) != nil || time.Now().Unix() > c.Exp {
		return c, false
	}
	return c, true
}

// ── ES256：认证服务持私钥签，网关只拿公钥验（公钥可以公开分发）────────────
func esSign(k *ecdsa.PrivateKey, c claims) string {
	body, _ := json.Marshal(c)
	h, p := esc([]byte(`{"alg":"ES256","typ":"JWT"}`)), esc(body)
	d := sha256.Sum256([]byte(h + "." + p))
	r, s, _ := ecdsa.Sign(rand.Reader, k, d[:])
	sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return h + "." + p + "." + esc(sig)
}

func esVerify(k *ecdsa.PublicKey, tok string) (claims, bool) {
	var c claims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return c, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return c, false
	}
	d := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(k, d[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return c, false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(body, &c) != nil || time.Now().Unix() > c.Exp {
		return c, false
	}
	return c, true
}

func bench(n int, fn func()) time.Duration {
	for i := 0; i < n/10; i++ { // 预热，避开首次分配的噪声
		fn()
	}
	t := time.Now()
	for i := 0; i < n; i++ {
		fn()
	}
	return time.Since(t) / time.Duration(n)
}

func main() {
	c := claims{Sub: "alice", Scope: "order:read", Exp: time.Now().Add(15 * time.Minute).Unix()}
	key := []byte("luban-47.4-demo-secret")
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	hsTok, esTok := hsSign(key, c), esSign(ec, c)

	// 远程内省：本机回环上的一个 HTTP 端点，模拟「每请求打一次鉴权服务」
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-User-Id", "alice")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cli := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}

	// 内省 + 缓存：命中时只是一次 map 查表
	cache := map[string]claims{"tok": c}

	hs := bench(200000, func() { hsVerify(key, hsTok) })
	es := bench(50000, func() { esVerify(&ec.PublicKey, esTok) })
	intro := bench(2000, func() {
		resp, err := cli.Get(srv.URL + "/verify")
		if err == nil {
			resp.Body.Close()
		}
	})
	mem := bench(1000000, func() { _ = cache["tok"] })

	fmt.Printf("%-24s %11s %13s %15s\n", "方案", "单次成本", "每 10k QPS 单核占用", "鉴权服务 QPS")
	fmt.Printf("%-24s %11s %13s %15s\n", "------------------------", "-----------", "---------------", "---------------")
	row := func(name string, d time.Duration, remote bool) {
		perCore := float64(time.Second) / float64(d) // 单核每秒能验多少次
		need := "0（无远程调用）"
		if remote {
			need = "10000"
		}
		fmt.Printf("%-24s %11s %12.1f%% %15s\n", name, d.Round(10*time.Nanosecond), 10000.0/perCore*100, need)
	}
	row("HS256 本地验签", hs, false)
	row("ES256 本地验签", es, false)
	row("本机回环内省(1 RTT)", intro, true)
	row("内省缓存命中(查表)", mem, false)

	fmt.Printf("\n本机回环一次内省 = %v；同机房 RTT 通常 0.2–2ms，比它慢 %.0f–%.0f 倍。\n",
		intro.Round(10*time.Nanosecond), 0.2e-3/float64(intro.Seconds())/1e0*1e0, 2e-3/float64(intro.Seconds()))
	fmt.Printf("按 2ms RTT 估：入口 10k QPS → 鉴权服务要扛 10k QPS，同时在飞的请求约 %.0f 个。\n", 10000*0.002)
	fmt.Printf("5 跳每跳都远程内省 → 鉴权服务 %d QPS，每个请求多 %.0f ms。\n", 10000*5, 5*2.0)
}
