package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

// 授权服务器的最小模型：只保留与“谁能换到令牌”有关的字段。
type authCode struct {
	ClientID    string
	RedirectURI string
	User        string
	Scope       string
	Challenge   string // PKCE 的 S256(code_verifier)
	Expires     time.Time
	Used        bool
}

type token struct {
	Value  string
	User   string
	Scope  string
	Expiry time.Time
}

type server struct {
	clientID    string
	redirectURI string
	codes       map[string]*authCode
	tokens      map[string]*token
}

func randomID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorize 是“用户点了同意”之后那一步。redirect_uri 必须和注册值逐字节相等，
// 不做前缀匹配、不做域名后缀匹配——否则 https://app.example.com.evil.com 也能收码。
func (s *server) authorize(clientID, redirectURI, user, scope, challenge string) (string, error) {
	if clientID != s.clientID {
		return "", fmt.Errorf("未知 client_id")
	}
	if redirectURI != s.redirectURI {
		return "", fmt.Errorf("redirect_uri 不匹配注册值")
	}
	if challenge == "" {
		return "", fmt.Errorf("公共客户端必须带 PKCE")
	}
	code := randomID()
	s.codes[code] = &authCode{
		ClientID: clientID, RedirectURI: redirectURI, User: user,
		Scope: scope, Challenge: challenge, Expires: time.Now().Add(time.Minute),
	}
	return code, nil
}

// exchange 是令牌端点：换令牌时必须证明“我就是当初发起授权的那个人”，
// 证明方式是把 code_verifier 交出来，服务端算 S256 后和存下的 challenge 比。
func (s *server) exchange(code, verifier, redirectURI string) (*token, error) {
	c, ok := s.codes[code]
	if !ok || c.Used || time.Now().After(c.Expires) {
		return nil, fmt.Errorf("code 无效、已用过或已过期")
	}
	if redirectURI != c.RedirectURI {
		return nil, fmt.Errorf("redirect_uri 与授权时不一致")
	}
	if s256(verifier) != c.Challenge {
		return nil, fmt.Errorf("PKCE 校验失败：verifier 与 challenge 不匹配")
	}
	c.Used = true // 授权码一次性
	t := &token{Value: randomID(), User: c.User, Scope: c.Scope, Expiry: time.Now().Add(10 * time.Minute)}
	s.tokens[t.Value] = t
	return t, nil
}

func (s *server) api(tok, need string) error {
	t, ok := s.tokens[tok]
	if !ok || time.Now().After(t.Expiry) {
		return fmt.Errorf("令牌无效或过期")
	}
	if need == "write" && t.Scope != "read write" {
		return fmt.Errorf("403：令牌 scope=%q，没有 write", t.Scope)
	}
	return nil
}

func main() {
	s := &server{
		clientID:    "web-app",
		redirectURI: "https://app.example.com/cb",
		codes:       map[string]*authCode{},
		tokens:      map[string]*token{},
	}

	verifier := randomID()
	challenge := s256(verifier)
	fmt.Printf("client 生成 verifier=%s...\nchallenge=S256(verifier)=%s...\n\n", verifier[:12], challenge[:12])

	fmt.Println("=== 1. redirect_uri 必须精确匹配 ===")
	for _, u := range []string{
		"https://app.example.com/cb",
		"https://app.example.com.cb.evil.com", // 后缀伪装
		"https://app.example.com/cb/../evil",  // 路径穿越
	} {
		_, err := s.authorize("web-app", u, "alice", "read", challenge)
		fmt.Printf("%-38s -> %v\n", u, err)
	}

	fmt.Println("\n=== 2. 授权码被中间人截获，但没有 verifier ===")
	code, _ := s.authorize("web-app", s.redirectURI, "alice", "read write", challenge)
	fmt.Printf("合法 code=%s...\n", code[:12])
	_, err := s.exchange(code, randomID(), s.redirectURI) // 攻击者自己编一个 verifier
	fmt.Printf("攻击者用自己的 verifier 换令牌: %v\n", err)

	fmt.Println("\n=== 3. 真正发起授权的人，用 verifier 换到令牌 ===")
	tok, err := s.exchange(code, verifier, s.redirectURI)
	fmt.Printf("换到 access_token=%s... scope=%q err=%v\n", tok.Value[:12], tok.Scope, err)

	fmt.Println("\n=== 4. 同一个 code 再换一次（重放）===")
	_, err = s.exchange(code, verifier, s.redirectURI)
	fmt.Printf("第二次兑换: %v\n", err)

	fmt.Println("\n=== 5. scope 决定能做什么：用户只同意 read ===")
	code2, _ := s.authorize("web-app", s.redirectURI, "bob", "read", challenge)
	tok2, _ := s.exchange(code2, verifier, s.redirectURI)
	fmt.Printf("读接口: %v\n", s.api(tok2.Value, "read"))
	fmt.Printf("写接口: %v\n", s.api(tok2.Value, "write"))

	fmt.Println("\n=== 6. access_token 是给这个应用的，不是“用户本人” ===")
	fmt.Printf("token 里只有 user=%s scope=%q；它没有任何签名，服务端删掉就失效\n", tok.User, tok.Scope)
}
