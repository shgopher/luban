package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const leeway = 60 * time.Second // 允许的时钟偏移

type tokenHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// Claims 只声明 RP 要用的字段；缺字段是零值，不会像 map 断言那样 panic。
type Claims struct {
	Iss   string          `json:"iss"`
	Sub   string          `json:"sub"`
	Aud   json.RawMessage `json:"aud"` // 可能是字符串，也可能是数组
	Azp   string          `json:"azp"`
	Exp   int64           `json:"exp"`
	Iat   int64           `json:"iat"`
	Nonce string          `json:"nonce"`
	Sid   string          `json:"sid"`
	Email string          `json:"email"`
}

// Verify 的顺序是固定的：先验签，再验声明。顺序反了，等于让攻击者用未验签的 JSON 决定信谁。
func (k *KeySet) Verify(ctx context.Context, raw, wantAud, wantNonce string, now time.Time) (*Claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, errors.New("JWT 段数不是 3")
	}

	rawH, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("header 不是 base64url")
	}
	var h tokenHeader
	if err := json.Unmarshal(rawH, &h); err != nil {
		return nil, fmt.Errorf("解析 header: %w", err)
	}
	// 白名单是枚举，不是“支持列表”：alg 由令牌自己选，等于让攻击者选。
	if h.Alg != "RS256" {
		return nil, fmt.Errorf("alg 不在白名单: %q", h.Alg)
	}

	pub, err := k.key(ctx, h.Kid)
	if err != nil {
		return nil, err
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) == 0 {
		return nil, errors.New("签名不是 base64url")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return nil, errors.New("验签失败")
	}

	rawP, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("payload 不是 base64url")
	}
	var c Claims
	if err := json.Unmarshal(rawP, &c); err != nil {
		return nil, fmt.Errorf("解析 claims: %w", err)
	}

	// 1) iss 必须和 discovery 的 issuer 完全一致：不校验，攻击者自建 IdP 签发 sub=admin 就能过。
	if c.Iss != k.issuer {
		return nil, fmt.Errorf("iss 不匹配: %q", c.Iss)
	}
	// 2) aud 必须包含自己；多 aud 时还要 azp 指向自己，防令牌串用。
	auds, err := parseAud(c.Aud)
	if err != nil {
		return nil, fmt.Errorf("aud 解析失败: %w", err)
	}
	if !contains(auds, wantAud) {
		return nil, fmt.Errorf("aud 不匹配: %v", auds)
	}
	if len(auds) > 1 && c.Azp != wantAud {
		return nil, fmt.Errorf("多 aud 但 azp=%q 不是 %q", c.Azp, wantAud)
	}
	// 3) 时间：exp 过期、iat 在未来都拒绝，两侧各留 60 秒给时钟漂移。
	if c.Exp == 0 {
		return nil, errors.New("缺 exp")
	}
	if now.After(time.Unix(c.Exp, 0).Add(leeway)) {
		return nil, errors.New("已过期")
	}
	if c.Iat > 0 && now.Add(leeway).Before(time.Unix(c.Iat, 0)) {
		return nil, errors.New("iat 在未来")
	}
	// 4) nonce 只在授权码流程里校验；密码模式拿到的 id_token 没有 nonce。
	if wantNonce != "" && c.Nonce != wantNonce {
		return nil, errors.New("nonce 不匹配")
	}
	return &c, nil
}

func parseAud(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("缺 aud")
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return nil, errors.New("aud 既不是字符串也不是字符串数组")
	}
	return many, nil
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
