package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"
)

// Session 是服务端保存的登录状态。客户端只拿到 sid，不拿这里面的任何字段。
type Session struct {
	User      string
	Role      string
	Created   time.Time
	LastSeen  time.Time
	CSRFToken string
}

// store 就是一个带锁的 map。生产里换成 Redis，语义不变：
// sid 是查找键，删掉键 = 立刻登出。
type store struct {
	m map[string]*Session
}

func newStore() *store { return &store{m: map[string]*Session{}} }

func randomID() string {
	b := make([]byte, 16) // 128 位：猜中的概率约 1/3.4e38
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// login 写会话。注意这里先删掉请求里带来的旧 sid，再发新 sid：
// 攻击者事先塞给受害者的 sid 从此作废，这叫会话固定（session fixation）防御。
func (s *store) login(w http.ResponseWriter, r *http.Request, user, role string) string {
	if old, err := r.Cookie("sid"); err == nil {
		delete(s.m, old.Value)
	}
	sid := randomID()
	s.m[sid] = &Session{
		User: user, Role: role,
		Created: time.Now(), LastSeen: time.Now(),
		CSRFToken: randomID(),
	}
	http.SetCookie(w, &http.Cookie{
		Name: "sid", Value: sid, Path: "/",
		HttpOnly: true,                 // JS 读不到，XSS 拿不走
		Secure:   true,                 // 只走 HTTPS
		SameSite: http.SameSiteLaxMode, // 跨站 POST 不带，挡掉大部分 CSRF
		MaxAge:   0,                    // 会话 Cookie：关浏览器即失效，服务端仍可撤销
	})
	return sid
}

// auth 是每个受保护接口都要过的一道门。
// 绝对过期 + 空闲过期两个都要有：前者防“记住我”无限续命，后者防共享电脑。
func (s *store) auth(r *http.Request) (*Session, error) {
	c, err := r.Cookie("sid")
	if err != nil {
		return nil, fmt.Errorf("没有 sid")
	}
	sess, ok := s.m[c.Value]
	if !ok {
		return nil, fmt.Errorf("sid 无效（已登出 / 被撤销）")
	}
	now := time.Now()
	if now.Sub(sess.Created) > time.Hour {
		delete(s.m, c.Value)
		return nil, fmt.Errorf("绝对过期（登录超过 1h）")
	}
	if now.Sub(sess.LastSeen) > 15*time.Minute {
		delete(s.m, c.Value)
		return nil, fmt.Errorf("空闲过期（15min 没操作）")
	}
	sess.LastSeen = now
	return sess, nil
}

func (s *store) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("sid"); err == nil {
		delete(s.m, c.Value) // 服务端删键，令牌立即失效，不等过期
	}
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: "", MaxAge: -1, Path: "/"})
}

func main() {
	st := newStore()

	fmt.Println("=== 1. 正常登录：客户端只拿到随机 sid ===")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/login", nil)
	sid := st.login(w, req, "alice", "user")
	fmt.Printf("Set-Cookie: %s\n", w.Header().Get("Set-Cookie"))
	fmt.Printf("服务端存的：user=%s role=%s（客户端完全看不到）\n", st.m[sid].User, st.m[sid].Role)

	fmt.Println("\n=== 2. 会话固定：攻击者先塞一个自己知道的 sid ===")
	fixed := "attacker-knows-this"
	st.m[fixed] = &Session{User: "", Role: "", Created: time.Now(), LastSeen: time.Now()}
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/login", nil)
	req2.AddCookie(&http.Cookie{Name: "sid", Value: fixed})
	newSid := st.login(w2, req2, "victim", "user")
	_, stillThere := st.m[fixed]
	fmt.Printf("登录前的 sid=%s 登录后还存在？%v（false = 已作废）\n", fixed, stillThere)
	fmt.Printf("登录后新 sid=%s，和旧的不同？%v\n", newSid, newSid != fixed)
	fmt.Printf("攻击者拿旧 sid 访问：%v\n", mustErr(st.auth(withCookie(req2, fixed))))

	fmt.Println("\n=== 3. 撤销：删服务端键，令牌立刻作废（JWT 做不到）===")
	req3 := withCookie(httptest.NewRequest("GET", "/me", nil), newSid)
	sess, err := st.auth(req3)
	fmt.Printf("登出前：err=%v user=%s\n", err, sess.User)
	st.logout(httptest.NewRecorder(), req3)
	fmt.Printf("登出后：%v\n", mustErr(st.auth(req3)))

	fmt.Println("\n=== 4. 改角色即时生效：只改服务端那份数据 ===")
	w4 := httptest.NewRecorder()
	sid4 := st.login(w4, httptest.NewRequest("POST", "/login", nil), "bob", "user")
	req4 := withCookie(httptest.NewRequest("GET", "/admin", nil), sid4)
	sess4, _ := st.auth(req4)
	fmt.Printf("改之前 role=%s\n", sess4.Role)
	st.m[sid4].Role = "admin" // 运营在后台点了一下
	sess4, _ = st.auth(req4)
	fmt.Printf("改之后 role=%s（下一个请求就是新值，无需等 token 过期）\n", sess4.Role)

	fmt.Println("\n=== 5. 空闲过期：15 分钟没请求就作废 ===")
	st.m[sid4].LastSeen = time.Now().Add(-16 * time.Minute)
	fmt.Printf("闲置 16 分钟后：%v\n", mustErr(st.auth(req4)))
}

func withCookie(r *http.Request, sid string) *http.Request {
	r.AddCookie(&http.Cookie{Name: "sid", Value: sid})
	return r
}

func mustErr(_ *Session, err error) error { return err }
