package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// 第二种实现：不自己维护 JWKS 缓存，交给 go-oidc 的 RemoteKeySet。
func main() {
	issuer := flag.String("issuer", "http://127.0.0.1:18080/realms/sso-demo", "issuer")
	aud := flag.String("aud", "billing", "client_id / aud")
	tokenFile := flag.String("token", "", "包含 id_token 的 JSON 文件")
	flag.Parse()
	if *tokenFile == "" {
		fmt.Fprintln(os.Stderr, "需要 -token")
		os.Exit(2)
	}

	raw, err := os.ReadFile(*tokenFile)
	if err != nil {
		panic(err)
	}
	var payload struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.IDToken == "" {
		panic(fmt.Sprintf("解析 token 文件: %v", err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	provider, err := oidc.NewProvider(ctx, *issuer)
	if err != nil {
		panic(err)
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: *aud})
	idToken, err := verifier.Verify(ctx, payload.IDToken)
	if err != nil {
		panic(err)
	}
	fmt.Printf("验签通过：iss=%s aud=%v sub=%s\n", idToken.Issuer, idToken.Audience, idToken.Subject)
	fmt.Printf("  exp=%s nonce=%q\n", idToken.Expiry.Format(time.RFC3339), idToken.Nonce)
	fmt.Println("JWKS 缓存与按 kid 取键由 go-oidc 的 RemoteKeySet 负责")
}
