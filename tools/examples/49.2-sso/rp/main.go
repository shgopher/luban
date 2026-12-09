package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"
)

// 生产版 RP：OIDC discovery + 按 kid 缓存的 JWKS + 完整声明校验。
// 用法见同目录 README；本文件只做命令行编排，核心在 keyset.go / verify.go。
func main() {
	var (
		mode      = flag.String("mode", "demo", "demo | stale | cold | bench")
		discovery = flag.String("discovery", "http://127.0.0.1:18080/realms/sso-demo/.well-known/openid-configuration", "OIDC discovery URL")
		wantAud   = flag.String("aud", "billing", "期望的 aud")
		ttl       = flag.Duration("ttl", 10*time.Minute, "JWKS 缓存 TTL")
		override  = flag.String("jwks", "", "覆盖 discovery 里的 jwks_uri（故障注入用）")
		token     = flag.String("token", "", "已签发的 id_token；留空则由 demo 模式现取")
		wantNonce = flag.String("nonce", "", "授权码流程里发出的 nonce；密码模式留空")
		base      = flag.String("base", "http://127.0.0.1:18080", "Keycloak 地址")
		realm     = flag.String("realm", "sso-demo", "realm")
		client    = flag.String("client", "billing", "client_id")
		user      = flag.String("user", "alice", "演示用户名")
		pass      = flag.String("pass", "alice", "演示用户密码")
		adminUser = flag.String("admin-user", "admin", "Keycloak 管理员")
		adminPass = flag.String("admin-pass", "admin", "Keycloak 管理员密码")
		benchN    = flag.Int("n", 5000, "bench 模式的验签次数")
	)
	flag.Parse()

	ctx := context.Background()
	logf := func(format string, a ...any) {
		fmt.Printf("[keyset] "+format+"\n", a...)
	}

	switch *mode {
	case "demo":
		ks, err := NewKeySet(ctx, *discovery, *ttl, *override, logf)
		if err != nil {
			fatal(err)
		}
		kc := &kcDemo{
			base: *base, realm: *realm, client: *client,
			user: *user, pass: *pass,
			adminUser: *adminUser, adminPass: *adminPass,
			hc: &httpClient,
		}
		if err := runDemo(ctx, ks, kc, *wantAud, *wantNonce, false); err != nil {
			fatal(err)
		}

	case "verify":
		if *token == "" {
			fatal(fmt.Errorf("verify 模式需要 -token"))
		}
		ks, err := NewKeySet(ctx, *discovery, *ttl, *override, logf)
		if err != nil {
			fatal(err)
		}
		if err := runVerify(ctx, ks, *token, *wantAud, *wantNonce); err != nil {
			fatal(err)
		}

	case "naive":
		ks, err := NewKeySet(ctx, *discovery, *ttl, *override, logf)
		if err != nil {
			fatal(err)
		}
		ks.setNaive()
		kc := &kcDemo{
			base: *base, realm: *realm, client: *client,
			user: *user, pass: *pass,
			adminUser: *adminUser, adminPass: *adminPass,
			hc: &httpClient,
		}
		if err := runDemo(ctx, ks, kc, *wantAud, *wantNonce, true); err != nil {
			fatal(err)
		}

	case "stale":
		if *token == "" {
			fatal(fmt.Errorf("stale 模式需要 -token"))
		}
		ks, err := NewKeySet(ctx, *discovery, *ttl, *override, logf)
		if err != nil {
			fatal(err)
		}
		if err := runStale(ctx, ks, *token, *wantAud, *wantNonce, *ttl); err != nil {
			fatal(err)
		}

	case "cold":
		if err := runCold(ctx, *discovery, *wantAud); err != nil {
			fatal(err)
		}

	case "bench":
		if *token == "" {
			fatal(fmt.Errorf("bench 模式需要 -token"))
		}
		ks, err := NewKeySet(ctx, *discovery, *ttl, *override, logf)
		if err != nil {
			fatal(err)
		}
		if err := runBench(ctx, ks, *token, *wantAud, *wantNonce, *benchN); err != nil {
			fatal(err)
		}

	default:
		fatal(fmt.Errorf("未知 mode %q", *mode))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}
