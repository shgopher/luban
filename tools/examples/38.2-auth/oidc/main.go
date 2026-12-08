package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// 演示用的对称密钥。真实 OIDC 用 RS256/ES256，验签方拿的是 JWKS 里的公钥；
// 这里只换算法，不换“先固定算法再验签”的规矩。
var key = []byte("idp-demo-key")

type claims struct {
	Iss   string `json:"iss"`
	Aud   string `json:"aud"`
	Sub   string `json:"sub"`
	Exp   int64  `json:"exp"`
	Nonce string `json:"nonce"`
	Email string `json:"email"`
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func sign(c claims) string {
	h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	p, _ := json.Marshal(c)
	hh, pp := b64(h), b64(p)
	m := hmac.New(sha256.New, key)
	m.Write([]byte(hh + "." + pp))
	return hh + "." + pp + "." + b64(m.Sum(nil))
}

// verifyIDToken 的检查顺序就是它该有的顺序：算法 → 签名 → 发行方 → 受众 → 过期 → nonce。
// 少任何一步，攻击者都能找到绕过路径。
func verifyIDToken(tok, wantIss, wantAud, wantNonce string) (*claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("不是三段式 JWT")
	}
	hdr := map[string]any{}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[0])
	if err := json.Unmarshal(raw, &hdr); err != nil {
		return nil, fmt.Errorf("header 解析失败")
	}
	if hdr["alg"] != "HS256" { // 白名单，不读 header 决定用什么算法
		return nil, fmt.Errorf("alg=%v 不在白名单", hdr["alg"])
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal([]byte(b64(m.Sum(nil))), []byte(parts[2])) {
		return nil, fmt.Errorf("签名不匹配")
	}
	var c claims
	body, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, fmt.Errorf("payload 解析失败")
	}
	if c.Iss != wantIss {
		return nil, fmt.Errorf("iss=%q，不是可信发行方", c.Iss)
	}
	if c.Aud != wantAud { // 防止把发给别的应用的 id_token 拿来用
		return nil, fmt.Errorf("aud=%q，不是本应用", c.Aud)
	}
	if time.Now().Unix() > c.Exp {
		return nil, fmt.Errorf("id_token 已过期")
	}
	if c.Nonce != wantNonce { // 防止重放与 mix-up
		return nil, fmt.Errorf("nonce 不匹配：这枚令牌不是本次登录的")
	}
	return &c, nil
}

func main() {
	const iss = "https://idp.example.com"
	const aud = "web-app"
	nonce := "n-3f9c1a"

	good := sign(claims{Iss: iss, Aud: aud, Sub: "u-1", Exp: time.Now().Add(5 * time.Minute).Unix(),
		Nonce: nonce, Email: "alice@example.com"})

	cases := []struct {
		name, tok, note string
	}{
		{"正常", good, "六个检查全过"},
		{"aud 是别的应用", sign(claims{Iss: iss, Aud: "admin-console", Sub: "u-1",
			Exp: time.Now().Add(5 * time.Minute).Unix(), Nonce: nonce}), "拿 A 应用的 id_token 登 B 应用"},
		{"已过期", sign(claims{Iss: iss, Aud: aud, Sub: "u-1",
			Exp: time.Now().Add(-time.Minute).Unix(), Nonce: nonce}), "验签对也没用"},
		{"nonce 被换", sign(claims{Iss: iss, Aud: aud, Sub: "u-1",
			Exp: time.Now().Add(5 * time.Minute).Unix(), Nonce: "n-attacker"}), "重放 / mix-up"},
		{"alg:none", b64([]byte(`{"alg":"none"}`)) + "." +
			b64([]byte(`{"iss":"https://idp.example.com","aud":"web-app","sub":"attacker","exp":`+
				fmt.Sprint(time.Now().Add(time.Hour).Unix())+`,"nonce":"`+nonce+`"}`)) + ".",
			"没有签名的“身份”"},
	}

	fmt.Println("=== 用同一套检查跑五种 id_token ===")
	for _, c := range cases {
		got, err := verifyIDToken(c.tok, iss, aud, nonce)
		if err != nil {
			fmt.Printf("[%s] 拒绝：%v → %s\n", c.name, err, c.note)
			continue
		}
		fmt.Printf("[%s] 通过：sub=%s email=%s → %s\n", c.name, got.Sub, got.Email, c.note)
	}

	fmt.Println("\n=== access_token 不是身份证明 ===")
	accessToken := "AT-" + b64([]byte("opaque-random-32-bytes"))[:20]
	fmt.Printf("access_token=%s...：它是不透明串，不是 JWT，读不出 sub\n", accessToken)
	userinfo := map[string]string{"sub": "u-1", "email": "alice@example.com"} // 服务端按 token 查出来的
	fmt.Printf("UserInfo 端点按 access_token 查到：sub=%s email=%s\n", userinfo["sub"], userinfo["email"])
	fmt.Println("结论：身份来自 id_token（谁登录的），UserInfo 提供的是补充资料；access_token 只用于调 API")
}
