package main

// 授权码 + PKCE 的最小内核：一次哈希、一张一次性 code 表。
// 没有 OAuth 库、没有网络，只用标准库，跑一遍就能看懂 PKCE 到底加在哪一步。

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
)

// challenge 是客户端给 verifier 做一次 SHA-256 再 base64url 的结果。
// base64url 指的是把 +/ 换成 -_、去掉末尾 = 的 base64，因为它要放进 URL 查询参数。
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authServer 只做两件事：发 code（记住 challenge）、换 token（校验 verifier 并销毁 code）。
type authServer struct {
	codes map[string]string // code -> 当初登记下来的 challenge
}

func (s *authServer) issue(ch string) string {
	code := fmt.Sprintf("code-%d", len(s.codes)+1)
	s.codes[code] = ch
	return code
}

func (s *authServer) exchange(code, verifier string) (string, error) {
	ch, ok := s.codes[code]
	if !ok {
		return "", fmt.Errorf("invalid_grant: code 不存在或已被用过")
	}
	delete(s.codes, code) // 一次性：先销毁，再比
	if challenge(verifier) != ch {
		return "", fmt.Errorf("invalid_grant: verifier 与 challenge 对不上")
	}
	return "access_token=at-" + code, nil
}

func main() {
	// 固定用例来自 RFC 7636 附录 B，读者可以自己用 shasum 复算这一个值。
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	ch := challenge(verifier)

	q := url.Values{"code_challenge": {ch}, "code_challenge_method": {"S256"}}
	fmt.Println("=== 第 1 步：客户端把 verifier 变成 challenge 发给授权服务器 ===")
	fmt.Printf("verifier       = %s\n", verifier)
	fmt.Printf("challenge(S256)= %s\n", ch)
	fmt.Printf("授权请求参数   = %s\n", q.Encode())
	fmt.Println("verifier 留在客户端内存里，不发出去；授权服务器只看到 challenge。")

	srv := &authServer{codes: map[string]string{}}
	code := srv.issue(ch)
	fmt.Printf("\n=== 第 2 步：用户登录后，授权服务器发一次性 code（%s）===\n", code)

	fmt.Println("\n=== 第 3 步：客户端拿 code + verifier 换令牌 ===")
	tok, err := srv.exchange(code, verifier)
	fmt.Printf("正确 verifier   -> %v / %v\n", tok, err)

	_, err = srv.exchange(code, verifier)
	fmt.Printf("同一个 code 再换 -> %v\n", err)

	code2 := srv.issue(ch)
	_, err = srv.exchange(code2, "attacker-guessed-verifier")
	fmt.Printf("换错 verifier   -> %v\n", err)
	fmt.Println("\n结论：截获 code 的人没有 verifier 换不出令牌；code 用过一次即作废，重放无效。")
}
