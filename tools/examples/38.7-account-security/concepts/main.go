package main

// 原理版四个最小片段：正文「暴力破解 / 撞库 / 验证码 / 防盗号」各摘一段。
// 只用标准库，go run . 直接出结果。

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"time"
)

type Credential struct{ Account, Password string }

func bruteForce(n int, perSecond float64) float64 {
	space := math.Pow(36, float64(n)) // 36 个字符，长度 n → 空间 36ⁿ
	return space / 2 / perSecond      // 平均试一半，再除以每秒次数 → 秒
}

func stuffing(pairs []Credential, login func(Credential) bool) (ok int) {
	for _, p := range pairs {
		if login(p) { // 每个账号只调用一次，失败计数永远停在 1
			ok++
		}
	}
	return ok
}

func backoff(fails int) time.Duration {
	if fails < 3 {
		return 0 // 前两次立刻重试，不影响手滑输错的人
	}
	d := time.Second << uint(fails-3) // 第 3 次起 1s、2s、4s……
	if d > time.Hour {
		return time.Hour // 封顶，避免合法用户等到明天
	}
	return d
}

func verifyOnce(store map[string]string, key, code string) bool {
	want, ok := store[key]
	if !ok || want != code {
		return false
	}
	delete(store, key) // 这一行就是「用过即废」
	return true
}

func issueCookie(w http.ResponseWriter, sid string) {
	http.SetCookie(w, &http.Cookie{
		Name: "sid", Value: sid, Path: "/",
		HttpOnly: true,                 // 页面脚本读不到
		Secure:   true,                 // 只走 HTTPS
		SameSite: http.SameSiteLaxMode, // 跨站 POST 不带
		MaxAge:   15 * 60,              // 15 分钟空闲窗口的起点
	})
}

func main() {
	fmt.Printf("暴力破解：6 位密码 1000 次/秒 → %.1f 天\n", bruteForce(6, 1000)/86400)

	pairs := []Credential{{"alice", "leaked-1"}, {"bob", "leaked-2"}, {"carol", "correct"}}
	login := func(c Credential) bool { return c.Password == "correct" }
	fmt.Printf("撞库：3 个账号各试 1 次 → 成功 %d 个；按账号失败计数最大 = 1\n", stuffing(pairs, login))

	fmt.Printf("指数退避：失败 2/3/5/20 次 → %v / %v / %v / %v\n",
		backoff(2), backoff(3), backoff(5), backoff(20))

	store := map[string]string{"sms:13800000000:login": "482913"}
	fmt.Printf("验证码：第一次用 → %v；同一码重放 → %v\n",
		verifyOnce(store, "sms:13800000000:login", "482913"),
		verifyOnce(store, "sms:13800000000:login", "482913"))

	rec := httptest.NewRecorder()
	issueCookie(rec, "sid-demo")
	fmt.Printf("防盗号：Set-Cookie = %s\n", rec.Header().Get("Set-Cookie"))
}
