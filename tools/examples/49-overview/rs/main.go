// 49 概论 · 生产版：一个最小的资源服务器，把「一次请求要过五关」接在真实 Keycloak 上。
// 五关：① 签名（JWKS，按 kid 取公钥）② 过期 ③ 权威源（Keycloak Admin API 问 enabled）
//
//	④ 策略（realm role → 权限）⑤ 撤销表（服务端记住的 sid）
//
// 用法见同目录 README.md；只依赖标准库。
package main

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type claims struct {
	Sub        string   `json:"sub"`
	Exp        int64    `json:"exp"`
	Iss        string   `json:"iss"`
	Aud        any      `json:"aud"`
	Sid        string   `json:"sid"`
	Azp        string   `json:"azp"`
	RealmRoles []string `json:"realm_access_roles"`
	raw        map[string]any
}

type disc struct {
	Issuer  string `json:"issuer"`
	JwksURI string `json:"jwks_uri"`
}

type jwks struct {
	Keys []struct {
		Kid string `json:"kid"`
		Kty string `json:"kty"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func get(u string, out any) error {
	r, err := http.Get(u)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 {
		return fmt.Errorf("%s → HTTP %d", u, r.StatusCode)
	}
	return json.Unmarshal(b, out)
}

func adminToken(base, user, pass string) (string, time.Duration, error) {
	start := time.Now()
	form := url.Values{"grant_type": {"password"}, "client_id": {"admin-cli"},
		"username": {user}, "password": {pass}}
	r, err := http.PostForm(base+"/realms/master/protocol/openid-connect/token", form)
	if err != nil {
		return "", time.Since(start), err
	}
	defer r.Body.Close()
	var v struct {
		AccessToken string `json:"access_token"`
	}
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 {
		return "", time.Since(start), fmt.Errorf("admin token HTTP %d: %s", r.StatusCode, b)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return "", time.Since(start), err
	}
	return v.AccessToken, time.Since(start), nil
}

// verify 是第 1 关：按 kid 取公钥，校验 RS256 签名，返回声明。
func verify(tok string, jwksURI string) (claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return claims{}, fmt.Errorf("不是三段式 JWS")
	}
	headRaw, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var head struct {
		Kid string `json:"kid"`
		Alg string `json:"alg"`
	}
	json.Unmarshal(headRaw, &head)
	if head.Alg != "RS256" {
		return claims{}, fmt.Errorf("alg=%q，只接受 RS256", head.Alg)
	}
	var set jwks
	if err := get(jwksURI, &set); err != nil {
		return claims{}, err
	}
	var pub *rsa.PublicKey
	for _, k := range set.Keys {
		if k.Kid != head.Kid {
			continue
		}
		nb, _ := base64.RawURLEncoding.DecodeString(k.N)
		eb, _ := base64.RawURLEncoding.DecodeString(k.E)
		pub = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}
	}
	if pub == nil {
		return claims{}, fmt.Errorf("JWKS 里没有 kid=%s", head.Kid)
	}
	return verifyWith(tok, pub)
}

// verifyWith 是第 1 关里真正吃 CPU 的那一段：验签 + 解出声明（公钥已就位）。
func verifyWith(tok string, pub *rsa.PublicKey) (claims, error) {
	parts := strings.Split(tok, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return claims{}, fmt.Errorf("签名验证失败")
	}
	bodyRaw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c claims
	if err := json.Unmarshal(bodyRaw, &c); err != nil {
		return claims{}, err
	}
	json.Unmarshal(bodyRaw, &c.raw)
	if ra, ok := c.raw["realm_access"].(map[string]any); ok {
		if roles, ok := ra["roles"].([]any); ok {
			for _, r := range roles {
				if s, ok := r.(string); ok {
					c.RealmRoles = append(c.RealmRoles, s)
				}
			}
		}
	}
	return c, nil
}

// fetchPub 拉一次 discovery + JWKS，按 kid 取出公钥。生产上这一步要缓存（见 49.2）。
func fetchPub(discovery, tok string) (disc, *rsa.PublicKey, error) {
	var d disc
	if err := get(discovery, &d); err != nil {
		return d, nil, err
	}
	parts := strings.Split(tok, ".")
	headRaw, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var head struct {
		Kid string `json:"kid"`
		Alg string `json:"alg"`
	}
	json.Unmarshal(headRaw, &head)
	var set jwks
	if err := get(d.JwksURI, &set); err != nil {
		return d, nil, err
	}
	for _, k := range set.Keys {
		if k.Kid != head.Kid {
			continue
		}
		nb, _ := base64.RawURLEncoding.DecodeString(k.N)
		eb, _ := base64.RawURLEncoding.DecodeString(k.E)
		return d, &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}, nil
	}
	return d, nil, fmt.Errorf("JWKS 里没有 kid=%s", head.Kid)
}

// 策略表：角色 → 允许的动作。真实系统里这是 49.3 的权限中心。
var rolePerm = map[string][]string{
	"order-reader": {"order:read"},
	"order-admin":  {"order:read", "order:write"},
}

func allowed(roles []string, need string) bool {
	for _, r := range roles {
		for _, p := range rolePerm[r] {
			if p == need {
				return true
			}
		}
	}
	return false
}

func loadRevoked(path string) map[string]bool {
	m := map[string]bool{}
	b, err := os.ReadFile(path)
	if err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func main() {
	var (
		mode      = flag.String("mode", "check", "check=走五关；stat=只测一次权威源查询的耗时")
		discovery = flag.String("discovery", "", "OIDC discovery 地址")
		aud       = flag.String("aud", "billing", "期望的客户端 ID")
		need      = flag.String("need", "order:read", "本次请求需要的权限")
		token     = flag.String("token", "", "待校验的 access_token")
		adminBase = flag.String("admin", "http://127.0.0.1:18080", "Keycloak 基地址")
		realm     = flag.String("realm", "iam-demo", "realm 名")
		revokedTo = flag.String("revoked", "revoked.json", "撤销表（sid 列表）")
		n         = flag.Int("n", 20, "stat 模式的请求次数")
	)
	flag.Parse()

	if *mode == "bench" {
		// 拆开算：验签本身多贵，拉一次 JWKS 多贵。
		_, pub, err := fetchPub(*discovery, *token)
		if err != nil {
			fmt.Println("失败：", err)
			os.Exit(1)
		}
		start := time.Now()
		for i := 0; i < *n; i++ {
			if _, err := verifyWith(*token, pub); err != nil {
				fmt.Println("失败：", err)
				os.Exit(1)
			}
		}
		per := time.Since(start) / time.Duration(*n)
		fmt.Printf("纯验签（RS256，公钥已在手里）：平均 %v（%d 次）\n",
			per.Round(time.Microsecond), *n)
		start = time.Now()
		for i := 0; i < 3; i++ {
			var d disc
			if err := get(*discovery, &d); err != nil {
				fmt.Println("失败：", err)
				os.Exit(1)
			}
			var set jwks
			if err := get(d.JwksURI, &set); err != nil {
				fmt.Println("失败：", err)
				os.Exit(1)
			}
		}
		fmt.Printf("拉一次 discovery + JWKS：平均 %v（3 次，本机回环）\n",
			(time.Since(start) / 3).Round(time.Microsecond))
		return
	}

	if *mode == "stat" {
		// 第 3 关的真实代价：每请求查一次权威源。
		at, _, err := adminToken(*adminBase, "admin", "admin")
		if err != nil {
			fmt.Println("失败：", err)
			os.Exit(1)
		}
		u := fmt.Sprintf("%s/admin/realms/%s/users?username=alice", *adminBase, *realm)
		var total time.Duration
		for i := 0; i < *n; i++ {
			start := time.Now()
			req, _ := http.NewRequest("GET", u, nil)
			req.Header.Set("Authorization", "Bearer "+at)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				fmt.Println("失败：", err)
				os.Exit(1)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			total += time.Since(start)
		}
		fmt.Printf("查一次权威源（GET /users?username=alice）：平均 %v（%d 次）\n",
			(total / time.Duration(*n)).Round(10*time.Microsecond), *n)
		return
	}

	var d disc
	if err := get(*discovery, &d); err != nil {
		fmt.Println("discovery 失败：", err)
		os.Exit(1)
	}

	// ① 签名
	start := time.Now()
	c, err := verify(*token, d.JwksURI)
	g1 := time.Since(start)
	if err != nil {
		fmt.Printf("① 签名      ✗ %v（%v）\n", err, g1.Round(time.Microsecond))
		fmt.Println("结论：401，后面四关不用看了")
		os.Exit(0)
	}
	fmt.Printf("① 签名      ✓ kid 命中，RS256 通过（%v）\n", g1.Round(time.Microsecond))

	// ② 过期 + iss/aud
	if time.Now().Unix() >= c.Exp {
		fmt.Printf("② 过期      ✗ exp 已过\n结论：401\n")
		os.Exit(0)
	}
	audOK := false
	switch v := c.Aud.(type) {
	case string:
		audOK = v == *aud
	case []any:
		for _, a := range v {
			if s, ok := a.(string); ok && s == *aud {
				audOK = true
			}
		}
	}
	if !audOK {
		fmt.Printf("② 过期      ✗ aud 不是 %s（拿别的应用的令牌来用）\n结论：401\n", *aud)
		os.Exit(0)
	}
	fmt.Printf("② 过期      ✓ 还剩 %v（aud=%v）\n", time.Until(time.Unix(c.Exp, 0)).Round(time.Second), c.Aud)

	// ③ 权威源：这个 sub 现在还在吗
	at, _, err := adminToken(*adminBase, "admin", "admin")
	if err != nil {
		fmt.Printf("③ 权威源    ✗ 查询失败：%v\n结论：503（fail-closed：问不到就不放行）\n", err)
		os.Exit(0)
	}
	start = time.Now()
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/admin/realms/%s/users/%s", *adminBase, *realm, c.Sub), nil)
	req.Header.Set("Authorization", "Bearer "+at)
	resp, err := http.DefaultClient.Do(req)
	g3 := time.Since(start)
	if err != nil {
		fmt.Printf("③ 权威源    ✗ 查询失败：%v\n结论：503（fail-closed）\n", err)
		os.Exit(0)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode == 404 {
		fmt.Printf("③ 权威源    ✗ 用户不存在（HTTP 404，%v）\n结论：401，账号已删\n", g3.Round(time.Microsecond))
		os.Exit(0)
	}
	var u struct {
		Enabled bool `json:"enabled"`
	}
	json.Unmarshal(body, &u)
	if !u.Enabled {
		fmt.Printf("③ 权威源    ✗ enabled=false（%v）\n结论：401，账号已停用——令牌本身还是好的，是人不算了\n", g3.Round(time.Microsecond))
		os.Exit(0)
	}
	fmt.Printf("③ 权威源    ✓ enabled=true（%v，一次 HTTP 往返）\n", g3.Round(time.Microsecond))

	// ④ 策略
	if !allowed(c.RealmRoles, *need) {
		fmt.Printf("④ 策略      ✗ 角色 %v 不含 %s\n结论：403，身份没问题，是权限不够\n", c.RealmRoles, *need)
		os.Exit(0)
	}
	fmt.Printf("④ 策略      ✓ 角色 %v 含 %s\n", c.RealmRoles, *need)

	// ⑤ 撤销表
	if loadRevoked(*revokedTo)[c.Sid] {
		fmt.Printf("⑤ 撤销      ✗ sid=%s 在撤销表里\n结论：401，令牌没到期但已被踢下线\n", c.Sid)
		os.Exit(0)
	}
	fmt.Printf("⑤ 撤销      ✓ sid=%s 不在撤销表里\n结论：200 放行（sub=%s，sid=%s）\n", c.Sid, c.Sub, c.Sid)
}
