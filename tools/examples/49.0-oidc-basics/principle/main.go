// 49.0 原理版：不用 Keycloak，用标准库起一个迷你 IdP，把授权码流程跑一遍。
// 目的是让"浏览器拿 code、后端拿 code 换凭证、state 防 CSRF"这三件事看得见。
// 完整可跑版在 tools/examples/49.0-oidc-basics/principle/main.go。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
)

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func main() {
	// 迷你 IdP：内存里只存一张"code → 用户"的一次性兑换表
	var mu sync.Mutex
	codes := map[string]string{}
	issued := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "webapp" {
			http.Error(w, "unknown client", 400)
			return
		}
		code := randHex(8) // 一次性授权码
		mu.Lock()
		codes[code] = "alice"
		mu.Unlock()
		w.Header().Set("Location", "http://localhost:9090/cb?code="+code+"&state="+q.Get("state"))
		w.WriteHeader(302) // 把浏览器送回 RP，只带 code，不带凭证
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		code := r.Form.Get("code")
		mu.Lock()
		user, ok := codes[code]
		if ok {
			delete(codes, code) // 关键一行：code 用一次就作废
		}
		issued++
		mu.Unlock()
		if !ok {
			http.Error(w, `{"error":"invalid_grant"}`, 400)
			return
		}
		fmt.Fprintf(w, `{"id_token":"signed-for-%s","token_type":"Bearer"}`, user)
	})
	idp := httptest.NewServer(mux)
	defer idp.Close()

	// RP 侧：生成 state，构造授权 URL（浏览器这一跳）
	state := randHex(8)
	authURL := idp.URL + "/auth?response_type=code&client_id=webapp&redirect_uri=" +
		url.QueryEscape("http://localhost:9090/cb") + "&scope=openid&state=" + state
	fmt.Println("① RP 生成 state=" + state + "，浏览器跳去 IdP 的 /auth")

	// 浏览器跟随 302，拿到回调（这里用 noFollow 客户端自己解析 Location）
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, _ := client.Get(authURL)
	loc, _ := url.Parse(resp.Header.Get("Location"))
	cb := loc.Query()
	fmt.Printf("② IdP 回 302，回调只带 code=%s… 和 state（不带任何令牌）\n", cb.Get("code")[:6])
	if cb.Get("state") != state {
		fmt.Println("   ✗ state 对不上，拒绝（这是防 CSRF 的关键检查）")
		return
	}
	fmt.Println("   ✓ state 一致，确认这次回调是自己发起的")

	// RP 后端拿 code 换凭证（浏览器全程看不到 client_secret）
	form := url.Values{"grant_type": {"authorization_code"}, "code": {cb.Get("code")}}
	resp2, _ := client.PostForm(idp.URL+"/token", form)
	buf := make([]byte, 256)
	n, _ := resp2.Body.Read(buf)
	fmt.Printf("③ RP 后端 POST /token（附 client_secret）→ %d %s\n", resp2.StatusCode, string(buf[:n]))
	fmt.Println("④ 再用同一个 code 换一次：")

	form2 := url.Values{"grant_type": {"authorization_code"}, "code": {cb.Get("code")}}
	resp3, _ := client.PostForm(idp.URL+"/token", form2)
	fmt.Printf("   → %d（code 一次性，第二次必失败）\n", resp3.StatusCode)
	fmt.Printf("兑换总次数=%d（成功 1 次 + 重放 1 次）\n", issued)
}
