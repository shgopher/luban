// 生成 APISIX jwt-auth 能验的两枚 HS256 token：一枚有效，一枚过期。
// 用法：go run ./token
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

func main() {
	now := time.Now()
	fmt.Println("VALID=" + sign("alice-secret", map[string]any{
		"key": "alice-key", "sub": "alice", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}))
	fmt.Println("EXPIRED=" + sign("alice-secret", map[string]any{
		"key": "alice-key", "sub": "alice", "iat": now.Add(-2 * time.Hour).Unix(), "exp": now.Add(-time.Hour).Unix(),
	}))
	fmt.Println("BOB_VALID=" + sign("bob-secret", map[string]any{
		"key": "bob-key", "sub": "bob", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}))
}

func sign(secret string, claims map[string]any) string {
	head, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	body, _ := json.Marshal(claims)
	unsigned := b64(head) + "." + b64(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(unsigned))
	return unsigned + "." + b64(mac.Sum(nil))
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
