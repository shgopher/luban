package main

// 第三方接入方视角：真的走一遍授权码 + PKCE，再故意踩四条失败路径。
// 不用 OAuth 库，因为这里要看清楚每一步发了什么参数、服务器回了什么。

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var (
	kc      = env("KC_BASE", "http://127.0.0.1:8080")
	apiBase = env("API_BASE", "http://127.0.0.1:8082")
	realm   = env("KC_REALM", "openapi")
	redir   = "http://127.0.0.1:8099/callback"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var noFollow = &http.Client{
	Timeout: 15e9,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// newBrowser 模拟一台浏览器：带 cookie，但不自动跟随跳转（要自己读 Location 里的 code）。
func newBrowser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Timeout: 15e9, Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func newVerifier() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// login 走“用户在弹出的登录页输密码”这一步：取表单 action，把账号密码提交回去，从跳转里抠出 code。
func login(b *http.Client, v, state string) (string, error) {
	q := url.Values{
		"client_id":             {"pkce-app"},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"redirect_uri":          {redir},
		"state":                 {state},
		"code_challenge":        {challenge(v)},
		"code_challenge_method": {"S256"},
	}
	resp, err := b.Get(kc + "/realms/" + realm + "/protocol/openid-connect/auth?" + q.Encode())
	if err != nil {
		return "", err
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	m := regexp.MustCompile(`id="kc-form-login"[^>]*action="([^"]+)"`).FindSubmatch(page)
	if m == nil {
		return "", fmt.Errorf("没找到登录表单，HTTP %d", resp.StatusCode)
	}
	form := url.Values{"username": {"alice"}, "password": {"alice-pass"}}
	for _, mm := range regexp.MustCompile(`name="([^"]+)"[^>]*value="([^"]*)"`).FindAllSubmatch(page, -1) {
		if n := string(mm[1]); n != "username" && n != "password" {
			form.Set(n, html.UnescapeString(string(mm[2])))
		}
	}
	resp, err = b.PostForm(html.UnescapeString(string(m[1])), form)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("登录后没有跳转，HTTP %d", resp.StatusCode)
	}
	u, _ := url.Parse(loc)
	if e := u.Query().Get("error"); e != "" {
		return "", fmt.Errorf("授权服务器返回 error=%s", e)
	}
	return u.Query().Get("code"), nil
}

// exchange 拿 code + verifier 换令牌；失败时把服务器的 error 原样带出来。
func exchange(code, verif string) (string, error) {
	resp, err := http.PostForm(kc+"/realms/"+realm+"/protocol/openid-connect/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redir},
		"client_id":     {"pkce-app"},
		"code_verifier": {verif},
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d error=%v，%v", resp.StatusCode, out["error"], out["error_description"])
	}
	return out["access_token"].(string), nil
}

// claims 只解码 JWT 的 payload（验签是平台侧的事，客户端看声明足以确认“这枚令牌是谁的”）。
func claims(tok string) string {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return "（不是 JWT）"
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "（payload 解不开）"
	}
	var m map[string]any
	json.Unmarshal(raw, &m)
	if f, ok := m["exp"].(float64); ok {
		m["exp"] = int64(f)
	}
	var sb strings.Builder
	for _, k := range []string{"iss", "aud", "azp", "preferred_username", "typ", "exp"} {
		if v, ok := m[k]; ok {
			fmt.Fprintf(&sb, "%s=%v ", k, v)
		}
	}
	return strings.TrimSpace(sb.String())
}

func introspect(tok string) bool {
	resp, err := http.PostForm(kc+"/realms/"+realm+"/protocol/openid-connect/token/introspect",
		url.Values{"token": {tok}, "token_type_hint": {"access_token"},
			"client_id": {"platform-api"}, "client_secret": {"platform-api-secret"}})
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var out struct {
		Active bool `json:"active"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	return out.Active
}

func callAPI(tok, idemKey string) (int, string) {
	req, _ := http.NewRequest("POST", apiBase+"/v1/orders", strings.NewReader(`{"amount":20000}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	if idemKey != "" {
		req.Header.Set("X-Idempotency-Key", idemKey)
	}
	resp, err := noFollow.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

// flow 是完整的一次授权：拿 verifier -> 登录 -> 换 token。
func flow(state string) (code, verifier, token string, err error) {
	verifier = newVerifier()
	code, err = login(newBrowser(), verifier, state)
	if err != nil {
		return "", verifier, "", err
	}
	token, err = exchange(code, verifier)
	return code, verifier, token, err
}

func main() {
	fmt.Println("=== 1. 授权码 + PKCE 全流程（Keycloak 25.0.6）===")
	v := newVerifier()
	fmt.Printf("本机生成的 code_verifier   = %s\n", v)
	fmt.Printf("发给授权服务器的 challenge = %s\n", challenge(v))

	code, err := login(newBrowser(), v, "st-main")
	if err != nil {
		fmt.Println("登录失败：", err)
		os.Exit(1)
	}
	fmt.Printf("回调地址里拿到的 code      = %s（长度 %d，不含任何用户信息）\n", code, len(code))

	tok, err := exchange(code, v)
	if err != nil {
		fmt.Println("换令牌失败：", err)
		os.Exit(1)
	}
	fmt.Printf("换到的令牌                 = access_token(...%s) expires_in=300\n", tok[len(tok)-8:])
	fmt.Printf("令牌里的声明               = %s\n", claims(tok))

	fmt.Println("\n=== 2. 这枚令牌能代表 alice 做什么 ===")
	fmt.Printf("平台自省这枚令牌           = active=%v\n", introspect(tok))
	c, b := callAPI(tok, "")
	fmt.Printf("POST /v1/orders           -> %d %s\n", c, b)
	fmt.Println("平台没有信任令牌里的任何字段，它拿令牌去问授权服务器“这枚现在还算数吗”。")

	fmt.Println("\n=== 3. 四条失败路径 ===")

	// 3a 重放授权码：Keycloak 把“同一个 code 换第二次”当攻击，连带撤销第一次发出的令牌。
	codeA, _, tokA, err := flow("st-replay")
	if err != nil {
		fmt.Println("3a 准备失败：", err)
	} else {
		fmt.Printf("3a 第一次换出的令牌 active=%v；再用同一个 code 换一次 -> ", introspect(tokA))
		_, err = exchange(codeA, v)
		fmt.Printf("%v\n", err)
		fmt.Printf("   连带效果：第一次换出的令牌现在 active=%v（重放算攻击，已发令牌一起作废）\n", introspect(tokA))
	}

	// 3b 换错 verifier：截获 code 的人没有 verifier。
	codeB, _, _, err := flow("st-badverifier")
	if err != nil {
		fmt.Println("3b 准备失败：", err)
	} else {
		_, err = exchange(codeB, "wrong-verifier-that-is-long-enough-to-pass-format-check")
		fmt.Printf("3b 换错 code_verifier     -> %v\n", err)
	}

	// 3c 机密客户端密钥写错：连令牌都不发。
	resp, _ := http.PostForm(kc+"/realms/"+realm+"/protocol/openid-connect/token", url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {"server-app"},
		"client_secret": {"not-the-real-secret"},
	})
	resp.Body.Close()
	fmt.Printf("3c 机密客户端密钥写错     -> HTTP %d（换不到令牌）\n", resp.StatusCode)

	// 3d 撤销：用户改密码 / 员工离职，平台要能立刻切断。
	fmt.Printf("3d 撤销前：active=%v，调用 API -> ", introspect(tok))
	c, b = callAPI(tok, "")
	fmt.Printf("%d %s\n", c, b)
	if err := revokeAlice(); err != nil {
		fmt.Println("   撤销失败：", err)
	} else {
		fmt.Println("   管理员让 alice 的全部会话下线（模拟改密码 / 离职）")
	}
	fmt.Printf("   撤销后：active=%v，调用 API -> ", introspect(tok))
	c, b = callAPI(tok, "")
	fmt.Printf("%d %s\n", c, b)

	fmt.Println("\n=== 4. 另一种授权：client_credentials（代表应用，不代表用户）===")
	resp, err = http.PostForm(kc+"/realms/"+realm+"/protocol/openid-connect/token", url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {"server-app"},
		"client_secret": {"server-app-secret"},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	var cc map[string]any
	json.NewDecoder(resp.Body).Decode(&cc)
	ccTok := cc["access_token"].(string)
	fmt.Printf("令牌里的声明               = %s\n", claims(ccTok))
	fmt.Println("没有用户身份：它代表 server-app 这个应用，不替任何用户做事。")
	c, b = callAPI(ccTok, "")
	fmt.Printf("POST /v1/orders           -> %d %s\n", c, b)
}

// revokeAlice 走管理接口把用户所有会话踢下线，用来验证“令牌可撤销”。
func revokeAlice() error {
	resp, err := http.PostForm(kc+"/realms/master/protocol/openid-connect/token", url.Values{
		"grant_type": {"password"}, "client_id": {"admin-cli"},
		"username": {"admin"}, "password": {"admin-pass"},
	})
	if err != nil {
		return err
	}
	var t map[string]any
	json.NewDecoder(resp.Body).Decode(&t)
	resp.Body.Close()
	admin, ok := t["access_token"].(string)
	if !ok {
		return fmt.Errorf("拿不到管理员令牌: %v", t)
	}

	req, _ := http.NewRequest("GET", kc+"/admin/realms/"+realm+"/users?username=alice", nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	resp, err = noFollow.Do(req)
	if err != nil {
		return err
	}
	var users []struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&users)
	resp.Body.Close()
	if len(users) == 0 {
		return fmt.Errorf("找不到用户 alice")
	}

	req, _ = http.NewRequest("POST", kc+"/admin/realms/"+realm+"/users/"+users[0].ID+"/logout", nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	resp, err = noFollow.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
