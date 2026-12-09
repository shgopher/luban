package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

var testB64 = base64.RawURLEncoding

func newTestKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func jwksBody(k *rsa.PublicKey, kid string) []byte {
	return jwksBodyKeys(map[string]*rsa.PublicKey{kid: k})
}

func jwksBodyKeys(keys map[string]*rsa.PublicKey) []byte {
	var list []map[string]string
	for kid, k := range keys {
		list = append(list, map[string]string{
			"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig",
			"n": testB64.EncodeToString(k.N.Bytes()),
			"e": testB64.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
		})
	}
	b, _ := json.Marshal(map[string]any{"keys": list})
	return b
}

func signRS256(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	p, _ := json.Marshal(claims)
	signing := testB64.EncodeToString(h) + "." + testB64.EncodeToString(p)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + testB64.EncodeToString(sig)
}

func claimsFor(key *rsa.PrivateKey, at time.Time) map[string]any {
	_ = key
	return map[string]any{
		"iss": "https://idp.test/realms/demo", "sub": "alice", "aud": "billing",
		"exp": at.Add(5 * time.Minute).Unix(), "iat": at.Unix(), "nonce": "n-1",
	}
}

// 一个假 IdP：/discovery 指到 /jwks，/jwks 按当前 key 返回。
func newFakeIdP(t *testing.T, kid string, pub *rsa.PublicKey, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		if fail != nil && fail.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(jwksBody(pub, kid))
	})
	mux.HandleFunc("/discovery", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"issuer": "https://idp.test/realms/demo", "jwks_uri": srv.URL + "/jwks",
		})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestKeySetRefreshesOnUnknownKid(t *testing.T) {
	keyA, keyB := newTestKey(t), newTestKey(t)
	pubA, pubB := &keyA.PublicKey, &keyB.PublicKey
	var body atomic.Value
	body.Store(jwksBody(pubA, "kA"))

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		w.Write(body.Load().([]byte))
	})
	mux.HandleFunc("/discovery", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"issuer": "https://idp.test/realms/demo", "jwks_uri": srv.URL + "/jwks"})
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	ks, err := NewKeySet(context.Background(), srv.URL+"/discovery", time.Hour, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tokA := signRS256(t, keyA, "kA", claimsFor(keyA, now))
	if _, err := ks.Verify(context.Background(), tokA, "billing", "n-1", now); err != nil {
		t.Fatalf("tokenA: %v", err)
	}

	// IdP 轮换：新 kid 签名，旧键仍留在 JWKS 里。
	body.Store(jwksBodyKeys(map[string]*rsa.PublicKey{"kA": pubA, "kB": pubB}))
	tokB := signRS256(t, keyB, "kB", claimsFor(keyB, now))
	if _, err := ks.Verify(context.Background(), tokB, "billing", "n-1", now); err != nil {
		t.Fatalf("tokenB 应触发刷新后通过: %v", err)
	}
	_, fetches, _ := ks.Stats()
	if fetches != 2 {
		t.Fatalf("期望 JWKS 拉取 2 次，实际 %d", fetches)
	}
	if _, err := ks.Verify(context.Background(), tokA, "billing", "n-1", now); err != nil {
		t.Fatalf("旧 token 应继续可用: %v", err)
	}
}

func TestStaleKeysSurviveJWKSFailure(t *testing.T) {
	key := newTestKey(t)
	var fail atomic.Bool
	srv := newFakeIdP(t, "k1", &key.PublicKey, &fail)
	ks, err := NewKeySet(context.Background(), srv.URL+"/discovery", time.Minute, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok := signRS256(t, key, "k1", claimsFor(key, now))
	if _, err := ks.Verify(context.Background(), tok, "billing", "n-1", now); err != nil {
		t.Fatal(err)
	}

	fail.Store(true)
	ks.expireForDemo()
	if _, err := ks.Verify(context.Background(), tok, "billing", "n-1", now); err != nil {
		t.Fatalf("JWKS 挂了也应能用旧键: %v", err)
	}
	_, fetches, _ := ks.Stats()
	if fetches != 1 {
		t.Fatalf("失败刷新不应增加成功计数，实际 %d", fetches)
	}
}

func TestRejectBadAlgAndClaims(t *testing.T) {
	key := newTestKey(t)
	srv := newFakeIdP(t, "k1", &key.PublicKey, nil)
	ks, err := NewKeySet(context.Background(), srv.URL+"/discovery", time.Minute, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()

	none := testB64.EncodeToString([]byte(`{"alg":"none","kid":"k1"}`)) + "." +
		testB64.EncodeToString([]byte(`{"iss":"https://idp.test/realms/demo","aud":"billing","sub":"admin","exp":9999999999}`)) + "."
	if _, err := ks.Verify(context.Background(), none, "billing", "", now); err == nil {
		t.Fatal("alg=none 必须被拒")
	}

	wrongAud := signRS256(t, key, "k1", claimsFor(key, now))
	if _, err := ks.Verify(context.Background(), wrongAud, "other-api", "", now); err == nil {
		t.Fatal("aud 不匹配必须被拒")
	}

	wrongNonce := signRS256(t, key, "k1", claimsFor(key, now))
	if _, err := ks.Verify(context.Background(), wrongNonce, "billing", "n-2", now); err == nil {
		t.Fatal("nonce 不匹配必须被拒")
	}

	expiredClaims := claimsFor(key, now.Add(-10*time.Minute))
	expired := signRS256(t, key, "k1", expiredClaims)
	if _, err := ks.Verify(context.Background(), expired, "billing", "n-1", now); err == nil {
		t.Fatal("过期令牌必须被拒")
	}

	noExp := claimsFor(key, now)
	delete(noExp, "exp")
	if _, err := ks.Verify(context.Background(), signRS256(t, key, "k1", noExp), "billing", "", now); err == nil {
		t.Fatal("缺 exp 必须被拒而不是 panic")
	}
}

func ExampleKeySet() {
	fmt.Println("见 verify.sh：真实 Keycloak 25.0.6 + 本程序")
	// Output: 见 verify.sh：真实 Keycloak 25.0.6 + 本程序
}
