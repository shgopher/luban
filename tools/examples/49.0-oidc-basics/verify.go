// 49.0 生产版：验 id_token 的最小 Go 程序（只用标准库）。
// 从 discovery 找 jwks_uri，按 kid 挑公钥，RS256 验签，再核 iss/aud/exp/nonce。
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
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func main() {
	base := "http://127.0.0.1:18090/realms/oidc-demo"
	client := "webapp"
	nonce := "no-490-xyz789"

	// 1. 读 id_token（RP 换到的那份，由 walkthrough 存盘）
	raw, err := os.ReadFile("tokens.json")
	must(err)
	var toks map[string]any
	must(json.Unmarshal(raw, &toks))
	idt := toks["id_token"].(string)
	parts := strings.Split(idt, ".")
	if len(parts) != 3 {
		must(fmt.Errorf("id_token 不是三段式，实际 %d 段", len(parts)))
	}

	// 2. 解头：拿 alg 与 kid（alg 白名单，别信 token 自己说用什么算法）
	headB, err := base64.RawURLEncoding.DecodeString(parts[0])
	must(err)
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	must(json.Unmarshal(headB, &head))
	fmt.Printf("① 解头       alg=%s kid=%s\n", head.Alg, head.Kid[:16]+"…")
	if head.Alg != "RS256" {
		must(fmt.Errorf("alg 不在白名单: %q", head.Alg))
	}

	// 3. 拉 JWKS，按 kid 挑签名公钥（use=sig，跳过加密用的 enc 键）
	resp, err := http.Get(base + "/protocol/openid-connect/certs")
	must(err)
	defer resp.Body.Close()
	var ks jwks
	must(json.NewDecoder(resp.Body).Decode(&ks))
	fmt.Printf("② 拉 JWKS    共 %d 把公钥\n", len(ks.Keys))
	var pub *rsa.PublicKey
	for _, k := range ks.Keys {
		if k.Kid != head.Kid || k.Kty != "RSA" || k.Use != "sig" {
			continue
		}
		nb, e1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, e2 := base64.RawURLEncoding.DecodeString(k.E)
		must(e1)
		must(e2)
		pub = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}
	}
	if pub == nil {
		must(fmt.Errorf("JWKS 里找不到 kid=%s 的签名公钥", head.Kid))
	}
	fmt.Printf("③ 按 kid 命中 use=sig 的 RSA 公钥（模数 %d 位）\n", pub.N.BitLen())

	// 4. RS256 验签：对 "头.载荷" 原文验第三段签名
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	must(err)
	must(rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig))
	fmt.Println("④ RS256 验签  ✓ 签名有效，内容没被改过")

	// 5. 核四条声明：签名只证明"没被改"，声明对不对要单独看
	claimB, err := base64.RawURLEncoding.DecodeString(parts[1])
	must(err)
	var c map[string]any
	must(json.Unmarshal(claimB, &c))
	if c["iss"] != base {
		must(fmt.Errorf("iss 不对: %v", c["iss"]))
	}
	aud, _ := c["aud"].(string)
	if aud != client {
		must(fmt.Errorf("aud 不对: %v", c["aud"]))
	}
	if c["nonce"] != nonce {
		must(fmt.Errorf("nonce 不对: %v", c["nonce"]))
	}
	exp := int64(c["exp"].(float64))
	left := exp - time.Now().Unix()
	if left <= 0 {
		must(fmt.Errorf("id_token 已过期"))
	}
	fmt.Printf("⑤ 核声明      iss ✓  aud=%s ✓  nonce ✓  还剩 %ds\n", aud, left)
	fmt.Printf("   主体 sub=%v，会话 sid=%v\n", c["sub"], c["sid"])
	fmt.Println("结论：身份断言成立，RP 可以据此建立本地会话")
}

func must(err error) {
	if err != nil {
		fmt.Println("✗", err)
		os.Exit(1)
	}
}
