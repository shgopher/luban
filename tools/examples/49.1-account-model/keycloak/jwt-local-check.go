// 49.1 生产版对照实验：资源端只做“本地验签”时，账号被禁用后旧令牌还能不能用？
//
// 用法（Keycloak 25.0.6 已启动，realm=acme）：
//
//	go run jwt-local-check.go "$ACCESS_TOKEN"
//
// 它只做三件事：从 JWKS 取公钥、验 RS256 签名、看 exp。
// 不查用户状态、不查会话——这正是很多网关和中间件的默认做法。
package main

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"
)

type jwks struct {
	Keys []struct {
		Kid string `json:"kid"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run jwt-local-check.go <access_token>")
		os.Exit(2)
	}
	kc := os.Getenv("KC_URL")
	if kc == "" {
		kc = "http://127.0.0.1:8080"
	}
	realm := os.Getenv("REALM")
	if realm == "" {
		realm = "acme"
	}

	parts := strings.Split(os.Args[1], ".")
	if len(parts) != 3 {
		fmt.Println("不是 JWT")
		os.Exit(1)
	}
	header := decode(parts[0])
	payload := decode(parts[1])
	sig := decode(parts[2])

	var h struct {
		Kid string `json:"kid"`
	}
	check(json.Unmarshal(header, &h))
	var claims struct {
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	check(json.Unmarshal(payload, &claims))

	// 1. 从 JWKS 里取 kid 对应的公钥
	resp, err := http.Get(kc + "/realms/" + realm + "/protocol/openid-connect/certs")
	check(err)
	defer resp.Body.Close()
	var set jwks
	check(json.NewDecoder(resp.Body).Decode(&set))
	var pub *rsa.PublicKey
	for _, k := range set.Keys {
		if k.Kid == h.Kid {
			pub = &rsa.PublicKey{
				N: new(big.Int).SetBytes(decode(k.N)),
				E: int(new(big.Int).SetBytes(decode(k.E)).Int64()),
			}
		}
	}
	if pub == nil {
		fmt.Println("JWKS 里没有 kid=", h.Kid)
		os.Exit(1)
	}

	// 2. 验签名（RS256 = SHA-256 + PKCS#1 v1.5）
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		fmt.Println("本地验签失败:", err)
		os.Exit(1)
	}

	// 3. 看过期时间
	left := time.Until(time.Unix(claims.Exp, 0)).Round(time.Second)
	if left <= 0 {
		fmt.Printf("签名有效，但已过期（过期 %s）\n", -left)
		os.Exit(1)
	}
	fmt.Printf("本地验签通过：sub=%s，剩余有效期 %s（没查用户状态与会话）\n", claims.Sub, left)
}

func decode(s string) []byte {
	out, err := base64.RawURLEncoding.DecodeString(s)
	check(err)
	return out
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
