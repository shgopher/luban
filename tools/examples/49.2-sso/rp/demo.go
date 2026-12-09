package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type kcDemo struct {
	base, realm, client, user, pass string
	adminUser, adminPass            string
	hc                              *http.Client
}

func (k *kcDemo) adminToken(ctx context.Context) (string, error) {
	form := url.Values{
		"grant_type": {"password"},
		"client_id":  {"admin-cli"},
		"username":   {k.adminUser},
		"password":   {k.adminPass},
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := k.postForm(ctx, k.base+"/realms/master/protocol/openid-connect/token", form, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("admin token 为空")
	}
	return out.AccessToken, nil
}

func (k *kcDemo) userToken(ctx context.Context) (string, error) {
	form := url.Values{
		"grant_type": {"password"},
		"client_id":  {k.client},
		"username":   {k.user},
		"password":   {k.pass},
		"scope":      {"openid"},
	}
	var out struct {
		IDToken string `json:"id_token"`
	}
	if err := k.postForm(ctx, k.base+"/realms/"+k.realm+"/protocol/openid-connect/token", form, &out); err != nil {
		return "", err
	}
	if out.IDToken == "" {
		return "", errors.New("id_token 为空（client 是否开启 direct access grants？）")
	}
	return out.IDToken, nil
}

func (k *kcDemo) postForm(ctx context.Context, endpoint string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := k.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}

// rotate 模拟一次真实的密钥轮换：新建一把更高优先级的 RS256 键。
// 旧键仍然留在 JWKS 里，直到所有旧 token / SSO Cookie 都过期——这正是“未知 kid 不应直接拒绝”的原因。
func (k *kcDemo) rotate(ctx context.Context, name string) error {
	tok, err := k.adminToken(ctx)
	if err != nil {
		return err
	}
	get := func(path string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.base+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := k.hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: HTTP %d %s", path, resp.StatusCode, body)
		}
		return body, nil
	}

	body, err := get("/admin/realms/" + k.realm)
	if err != nil {
		return err
	}
	var realm struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &realm); err != nil {
		return err
	}

	keysBody, err := get("/admin/realms/" + k.realm + "/keys")
	if err != nil {
		return err
	}
	var keySet struct {
		Keys []struct {
			Type             string `json:"type"`
			Algorithm        string `json:"algorithm"`
			Status           string `json:"status"`
			ProviderPriority int    `json:"providerPriority"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(keysBody, &keySet); err != nil {
		return err
	}
	priority := 100
	for _, kk := range keySet.Keys {
		if kk.Type == "RSA" && kk.Algorithm == "RS256" && kk.Status == "ACTIVE" && kk.ProviderPriority > priority {
			priority = kk.ProviderPriority
		}
	}
	priority += 100 // 每次轮换都比现有活动键高，Keycloak 才会把它设为新活动键

	payload := map[string]any{
		"name":         name,
		"providerId":   "rsa-generated",
		"providerType": "org.keycloak.keys.KeyProvider",
		"parentId":     realm.ID,
		"config": map[string][]string{
			"priority":  {fmt.Sprintf("%d", priority)},
			"enabled":   {"true"},
			"active":    {"true"},
			"algorithm": {"RS256"},
			"keySize":   {"2048"},
		},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.base+"/admin/realms/"+k.realm+"/components", strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := k.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("创建新密钥: HTTP %d %s", resp.StatusCode, b)
	}
	return nil
}

func kidOf(raw string) string {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return ""
	}
	h, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ""
	}
	var head struct {
		Kid string `json:"kid"`
	}
	json.Unmarshal(h, &head)
	return head.Kid
}

func runDemo(ctx context.Context, ks *KeySet, kc *kcDemo, wantAud, wantNonce string, naive bool) error {
	step := 0
	p := func(format string, a ...any) {
		step++
		fmt.Printf("%d) "+format+"\n", append([]any{step}, a...)...)
	}

	t1, err := kc.userToken(ctx)
	if err != nil {
		return err
	}
	c1, err := ks.Verify(ctx, t1, wantAud, wantNonce, time.Now())
	if err != nil {
		return fmt.Errorf("token1 应通过: %w", err)
	}
	keys, fetches, age := ks.Stats()
	p("冷启动：JWKS 拉取 %d 次，缓存 %d 把公钥（构建后 %.0f ms）", fetches, keys, age.Seconds()*1000)
	p("校验 token1（kid=%s）→ 通过，sub=%s", kidOf(t1), c1.Sub)

	// 轮换：新键优先级 200，旧键仍在 JWKS 里。
	oldKid := kidOf(t1)
	if err := kc.rotate(ctx, fmt.Sprintf("rotated-%d", time.Now().Unix())); err != nil {
		return fmt.Errorf("轮换密钥: %w", err)
	}
	var t2 string
	deadline := time.Now().Add(10 * time.Second)
	for {
		t2, err = kc.userToken(ctx)
		if err != nil {
			return err
		}
		if kidOf(t2) != oldKid {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("轮换后 10 秒仍用旧 kid 签发")
		}
		time.Sleep(200 * time.Millisecond)
	}
	_, fetchesBefore, _ := ks.Stats()
	p("轮换完成：新 token 的 kid=%s（旧 kid=%s）", kidOf(t2), oldKid)
	if naive {
		p("校验 token2（naive：只按 TTL 缓存，未知 kid 直接拒绝）")
		if _, err := ks.Verify(ctx, t2, wantAud, wantNonce, time.Now()); err == nil {
			return errors.New("naive 模式预期失败，实际通过")
		} else {
			fmt.Printf("   ❌ 401：%v\n", err)
		}
		if _, err := ks.Verify(ctx, t1, wantAud, wantNonce, time.Now()); err != nil {
			return fmt.Errorf("旧 token 应继续可用: %w", err)
		}
		p("旧 token1 仍通过：已经签发的会话不受影响，坏的是新登录")
		return nil
	}
	p("校验 token2：本地缓存未命中 → 强制刷新一次 JWKS")

	c2, err := ks.Verify(ctx, t2, wantAud, wantNonce, time.Now())
	if err != nil {
		return fmt.Errorf("token2 应通过: %w", err)
	}
	_, fetchesAfter, _ := ks.Stats()
	p("校验 token2 → 通过，sub=%s；JWKS 拉取次数 %d → %d", c2.Sub, fetchesBefore, fetchesAfter)

	c1b, err := ks.Verify(ctx, t1, wantAud, wantNonce, time.Now())
	if err != nil {
		return fmt.Errorf("token1 轮换后仍应通过: %w", err)
	}
	p("再验 token1（旧 kid）→ 通过（旧键仍在缓存与 JWKS 里），sub=%s", c1b.Sub)
	return nil
}

func runStale(ctx context.Context, ks *KeySet, token, wantAud, wantNonce string, ttl time.Duration) error {
	if _, err := ks.Verify(ctx, token, wantAud, wantNonce, time.Now()); err != nil {
		return err
	}
	fmt.Printf("1) 缓存预热完成，TTL=%s\n", ttl)
	ks.expireForDemo()
	ks.breakJWKSForDemo("http://127.0.0.1:1/certs")
	fmt.Println("2) 缓存已过期，jwks_uri 改成 http://127.0.0.1:1/certs（模拟 IdP 的 JWKS 端点不可用）")
	if _, err := ks.Verify(ctx, token, wantAud, wantNonce, time.Now()); err != nil {
		return fmt.Errorf("旧键仍应可用: %w", err)
	}
	_, fetches, _ := ks.Stats()
	fmt.Printf("3) 刷新失败，但旧键继续验签 → 通过；JWKS 拉取次数仍为 %d（没有清空缓存）\n", fetches)
	return nil
}

func runCold(ctx context.Context, discovery, wantAud string) error {
	fmt.Println("1) 冷启动，直接指向不可用的 JWKS 端点（无任何缓存可用）")
	_, err := NewKeySet(ctx, discovery, time.Minute, "http://127.0.0.1:1/certs", func(format string, a ...any) {
		fmt.Printf("   "+format+"\n", a...)
	})
	if err == nil {
		return errors.New("预期启动失败，实际成功")
	}
	fmt.Printf("2) 启动失败：%v\n3) 拒绝放行（fail-closed）：没有可信公钥时，宁可不可用，也不接受未验签的令牌\n", err)
	os.Exit(1)
	return nil // 不会执行到，只为通过编译
}

func runVerify(ctx context.Context, ks *KeySet, token, wantAud, wantNonce string) error {
	c, err := ks.Verify(ctx, token, wantAud, wantNonce, time.Now())
	if err != nil {
		return err
	}
	auds, _ := parseAud(c.Aud)
	keys, fetches, age := ks.Stats()
	fmt.Printf("验签通过：kid=%s\n", kidOf(token))
	fmt.Printf("  iss=%s  aud=%v  azp=%s\n", c.Iss, auds, c.Azp)
	fmt.Printf("  sub=%s  sid=%s  nonce=%q\n", c.Sub, c.Sid, c.Nonce)
	fmt.Printf("  exp=%s（还剩 %s）\n", time.Unix(c.Exp, 0).Format(time.RFC3339), time.Until(time.Unix(c.Exp, 0)).Round(time.Second))
	fmt.Printf("缓存：%d 把公钥，已拉取 %d 次，缓存年龄 %s\n", keys, fetches, age.Round(time.Millisecond))
	return nil
}

func runBench(ctx context.Context, ks *KeySet, token, wantAud, wantNonce string, n int) error {
	if _, err := ks.Verify(ctx, token, wantAud, wantNonce, time.Now()); err != nil {
		return err
	}
	start := time.Now()
	for i := 0; i < n; i++ {
		if _, err := ks.Verify(ctx, token, wantAud, wantNonce, time.Now()); err != nil {
			return err
		}
	}
	perVerify := time.Since(start) / time.Duration(n)

	start = time.Now()
	for i := 0; i < 20; i++ {
		if err := ks.refresh(ctx, true); err != nil {
			return err
		}
	}
	perFetch := time.Since(start) / 20

	fmt.Printf("verify 次数=%d，平均 %s/次\n", n, perVerify)
	fmt.Printf("JWKS 拉取次数=20，平均 %s/次（本机回环）\n", perFetch)
	fmt.Printf("比值：一次 JWKS 拉取 ≈ %d 次本地验签\n", int(perFetch/perVerify))
	return nil
}
