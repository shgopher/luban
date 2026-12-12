// 生产版演示：真实 HTTP(S) 请求、真实 Cookie / Authorization 头、真实 401 与可退开关。
// 只用标准库；httptest.NewTLSServer 提供本地 HTTPS，srv.Client() 信任它的自签证书。
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"
)

type session struct{ User, Role string }

type authServer struct {
	sessions   map[string]session
	secret     []byte
	jwtEnabled bool // 可退开关：关掉验签后 JWT 入口返回 503，Session 仍可用
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (s *authServer) sign(claims map[string]any) string {
	head := b64([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, _ := json.Marshal(claims)
	payload := b64(body)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(head + "." + payload))
	return head + "." + payload + "." + b64(mac.Sum(nil))
}

// verify 把算法白名单写死，不读 header 决定验签方式——这是 alg:none 的正解。
func (s *authServer) verify(tok string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("不是三段式 JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("header 解码失败")
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(raw, &hdr); err != nil {
		return nil, fmt.Errorf("header 解析失败")
	}
	if hdr.Alg != "HS256" {
		return nil, fmt.Errorf("alg=%q 不在白名单", hdr.Alg)
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal([]byte(b64(mac.Sum(nil))), []byte(parts[2])) {
		return nil, fmt.Errorf("签名不匹配")
	}
	body, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, fmt.Errorf("payload 解析失败")
	}
	if exp, _ := claims["exp"].(float64); time.Now().Unix() > int64(exp) {
		return nil, fmt.Errorf("令牌已过期")
	}
	return claims, nil
}

func (s *authServer) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		sid := randomID()
		s.sessions[sid] = session{User: "alice", Role: "user"}
		http.SetCookie(w, &http.Cookie{
			Name: "sid", Value: sid, Path: "/",
			HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		})
		fmt.Fprint(w, "login ok")
	})

	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sid")
		if err != nil {
			http.Error(w, "session cookie missing", http.StatusUnauthorized)
			return
		}
		sess, ok := s.sessions[c.Value]
		if !ok {
			http.Error(w, "session invalid (revoked)", http.StatusUnauthorized)
			return
		}
		fmt.Fprintf(w, "200 user=%s role=%s", sess.User, sess.Role)
	})

	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("sid"); err == nil {
			delete(s.sessions, c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "", Path: "/", MaxAge: -1})
		fmt.Fprint(w, "logout ok")
	})

	mux.HandleFunc("POST /promote", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("sid"); err == nil {
			if sess, ok := s.sessions[c.Value]; ok {
				sess.Role = "admin"
				s.sessions[c.Value] = sess
			}
		}
		fmt.Fprint(w, "promote ok")
	})

	mux.HandleFunc("GET /token", func(w http.ResponseWriter, r *http.Request) {
		tok := s.sign(map[string]any{
			"sub": "alice", "role": "user", "exp": float64(time.Now().Add(10 * time.Minute).Unix()),
		})
		fmt.Fprint(w, tok)
	})

	mux.HandleFunc("GET /jwt/me", func(w http.ResponseWriter, r *http.Request) {
		if !s.jwtEnabled {
			http.Error(w, "JWT disabled; fallback to session", http.StatusServiceUnavailable)
			return
		}
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			http.Error(w, "bearer token missing", http.StatusUnauthorized)
			return
		}
		claims, err := s.verify(strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		fmt.Fprintf(w, "200 sub=%v role=%v", claims["sub"], claims["role"])
	})

	return mux
}

func main() {
	fallback := flag.Bool("fallback", false, "关闭 JWT 验签，演示回退到 Session")
	flag.Parse()

	s := &authServer{
		sessions:   map[string]session{},
		secret:     []byte("demo-secret-not-for-production"),
		jwtEnabled: !*fallback,
	}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()

	// srv.Client() 每次返回同一个 *http.Client，必须复制值再分别设 Jar。
	base := srv.Client() // 信任本 TLS 测试服务器的自签证书
	client := *base
	jar, _ := cookiejar.New(nil)
	client.Jar = jar // 浏览器自动带 Cookie 的行为由 CookieJar 模拟
	// rawClient 不带 CookieJar，用来手动重放“被复制走的旧 sid”。
	rawClient := *base
	rawClient.Jar = nil

	doWith := func(c *http.Client, title, method, path, token, cookie string) string {
		req, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			panic(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != "" {
			req.Header.Set("Cookie", "sid="+cookie)
		}
		resp, err := c.Do(req)
		if err != nil {
			panic(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		full := strings.TrimSpace(string(body))
		disp := full
		if len(disp) > 52 {
			disp = disp[:52] + "..."
		}
		fmt.Printf("%s -> %d %s\n", title, resp.StatusCode, disp)
		if strings.HasSuffix(path, "/login") {
			fmt.Printf("  Set-Cookie: %s\n", resp.Header.Get("Set-Cookie"))
		}
		return full
	}
	do := func(title, method, path, token string) string {
		return doWith(&client, title, method, path, token, "")
	}

	if *fallback {
		fmt.Println("=== 降级启动：-fallback 关掉 JWT 验签 ===")
		do("POST /login", "POST", "/login", "")
		do("GET /jwt/me（JWT 已关）", "GET", "/jwt/me", "any-token")
		do("GET /me（Session 仍可用）", "GET", "/me", "")
		return
	}

	fmt.Println("=== 1. 真实 Set-Cookie 与自动携带 ===")
	do("POST /login", "POST", "/login", "")
	do("GET /me（客户端没写代码带 Cookie）", "GET", "/me", "")

	fmt.Println("\n=== 2. 撤销：删服务端会话，被复制走的旧 sid 立刻 401 ===")
	u, _ := url.Parse(srv.URL)
	sid := jar.Cookies(u)[0].Value // 模拟攻击者提前复制走的号码牌
	do("POST /logout", "POST", "/logout", "")
	do("GET /me（登出后，浏览器 Cookie 已清）", "GET", "/me", "")
	doWith(&rawClient, "GET /me（重放复制走的旧 sid）", "GET", "/me", "", sid)

	fmt.Println("\n=== 3. 改角色：只改服务端那份状态 ===")
	do("POST /login（重新登录）", "POST", "/login", "")
	do("GET /me（改之前）", "GET", "/me", "")
	do("POST /promote", "POST", "/promote", "")
	do("GET /me（改之后）", "GET", "/me", "")

	fmt.Println("\n=== 4. Bearer：合法、篡改、alg:none ===")
	tok := do("GET /token", "GET", "/token", "")
	do("GET /jwt/me（合法令牌）", "GET", "/jwt/me", tok)
	parts := strings.Split(tok, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	tampered := strings.Replace(string(payload), `"role":"user"`, `"role":"admin"`, 1)
	badTok := parts[0] + "." + b64([]byte(tampered)) + "." + parts[2]
	do("GET /jwt/me（改 role 不签名）", "GET", "/jwt/me", badTok)
	noneTok := b64([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + parts[1] + "."
	do("GET /jwt/me（alg:none）", "GET", "/jwt/me", noneTok)

	fmt.Println("\n=== 5. 可退：关闭验签开关，JWT 入口返回 503，Session 不受影响 ===")
	s.jwtEnabled = false // 演示开关翻转；生产上放启动参数或配置中心
	do("GET /jwt/me（关闭验签后）", "GET", "/jwt/me", tok)
	do("GET /me（关闭验签后）", "GET", "/me", "")
}
