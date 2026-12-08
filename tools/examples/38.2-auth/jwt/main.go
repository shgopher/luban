package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var secret = []byte("server-side-secret")

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func mac(key []byte, header, payload string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(header + "." + payload))
	return b64(m.Sum(nil))
}

// issue 正常签发：HS256 + 服务端密钥。
func issue(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	hh, pp := b64(h), b64(p)
	return hh + "." + pp + "." + mac(secret, hh, pp)
}

func decode(seg string) map[string]any {
	raw, _ := base64.RawURLEncoding.DecodeString(seg)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return m
}

// verifyWeak：相信 header 里的 alg（真实世界的经典漏洞）。
func verifyWeak(tok string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("格式错误")
	}
	hdr := decode(parts[0])
	if hdr["alg"] == "none" {
		return decode(parts[1]), nil // 没有签名就不校验
	}
	if mac(secret, parts[0], parts[1]) != parts[2] {
		return nil, fmt.Errorf("签名不匹配")
	}
	return decode(parts[1]), nil
}

// verifySafe：算法白名单写死 + 常量时间比较 + 过期校验。
func verifySafe(tok string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("格式错误")
	}
	hdr := decode(parts[0])
	if hdr["alg"] != "HS256" {
		return nil, fmt.Errorf("拒绝：算法 %q 不在白名单", hdr["alg"])
	}
	if !hmac.Equal([]byte(mac(secret, parts[0], parts[1])), []byte(parts[2])) {
		return nil, fmt.Errorf("签名不匹配")
	}
	claims := decode(parts[1])
	if exp, ok := claims["exp"].(float64); !ok || time.Now().Unix() > int64(exp) {
		return nil, fmt.Errorf("令牌已过期")
	}
	return claims, nil
}

// verifyRSAWeak：验 RS256 时按 header 选算法，公钥当 HMAC 密钥用——RS256→HS256 混淆。
func verifyRSAWeak(tok string, pub *rsa.PublicKey) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	hdr := decode(parts[0])
	pubDER, _ := x509.MarshalPKIXPublicKey(pub) // 公钥是公开的，攻击者也有
	switch hdr["alg"] {
	case "RS256":
		return decode(parts[1]), nil // 演示里省略 RSA 验签，只留分派逻辑
	case "HS256":
		if mac(pubDER, parts[0], parts[1]) == parts[2] {
			return decode(parts[1]), nil
		}
	}
	return nil, fmt.Errorf("签名不匹配")
}

func main() {
	good := issue(map[string]any{"sub": "u-1", "role": "user", "exp": time.Now().Add(time.Hour).Unix()})
	fmt.Printf("合法令牌: %s...\n", good[:36])

	forged := b64([]byte(`{"alg":"none","typ":"JWT"}`)) + "." +
		b64([]byte(`{"sub":"attacker","role":"admin"}`)) + ".x"

	fmt.Println("\n=== 同一枚伪造令牌，两个实现 ===")
	if c, err := verifyWeak(forged); err == nil {
		fmt.Printf("弱校验: 接受！sub=%v role=%v\n", c["sub"], c["role"])
	} else {
		fmt.Printf("弱校验: 拒绝（%v）\n", err)
	}
	if _, err := verifySafe(forged); err != nil {
		fmt.Printf("强校验: 拒绝（%v）\n", err)
	}

	parts := strings.Split(good, ".")
	tampered := parts[0] + "." + b64([]byte(`{"sub":"u-1","role":"admin","exp":`+
		fmt.Sprint(time.Now().Add(time.Hour).Unix())+`}`)) + "." + parts[2]
	fmt.Println("\n=== 篡改载荷（签名不变）===")
	if _, err := verifySafe(tampered); err != nil {
		fmt.Printf("强校验: 拒绝（%v）\n", err)
	}
	fmt.Printf("（两个令牌长度只差 %d 字节：%d vs %d——不能靠长度发现篡改）\n",
		len(tampered)-len(good), len(good), len(tampered))

	fmt.Println("\n=== 过期令牌：验签通过也不放行 ===")
	expired := issue(map[string]any{"sub": "u-1", "exp": time.Now().Add(-time.Minute).Unix()})
	if _, err := verifySafe(expired); err != nil {
		fmt.Printf("强校验: 拒绝（%v）\n", err)
	}

	fmt.Println("\n=== RS256→HS256 混淆：公钥当 HMAC 密钥 ===")
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	pubDER, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	ah, ap := b64([]byte(`{"alg":"HS256","typ":"JWT"}`)), b64([]byte(`{"sub":"attacker","role":"admin"}`))
	attackerTok := ah + "." + ap + "." + mac(pubDER, ah, ap) // 密钥就是那串公开的公钥字节
	if c, err := verifyRSAWeak(attackerTok, &priv.PublicKey); err == nil {
		fmt.Printf("按 header 选算法的验签: 接受！sub=%v role=%v\n", c["sub"], c["role"])
	} else {
		fmt.Printf("按 header 选算法的验签: 拒绝（%v）\n", err)
	}
	fmt.Println("（修法不是“再验一次 RS256”，而是先固定 alg=RS256，再谈验签）")
}
