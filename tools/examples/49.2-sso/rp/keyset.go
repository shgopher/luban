package main

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

var httpClient = http.Client{Timeout: 5 * time.Second}

// discoveryDoc 只取 RP 真正需要的两个字段。
type discoveryDoc struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksDoc struct {
	Keys []jwk `json:"keys"`
}

// KeySet 是“按 kid 索引 + TTL + 失败保留旧值”的公钥缓存。
//
// 它解决三件事：
//  1. 正常请求只在本地查 map，不访问 IdP；
//  2. IdP 轮换密钥后，新 kid 未命中时强制刷新一次；
//  3. JWKS 暂时拉不到时，继续用旧公钥验签（旧 token 还没过期），而不是全站 401。
type KeySet struct {
	issuer  string
	jwksURI string
	client  *http.Client
	ttl     time.Duration
	logf    func(string, ...any)

	refreshMu sync.Mutex // 同一时刻只允许一个刷新，等待者进来后会发现缓存已更新

	mu         sync.RWMutex
	keys       map[string]*rsa.PublicKey
	fetched    time.Time
	fetchCount int
	lastForced time.Time
	naive      bool
}

// NewKeySet 先读 discovery，再拉一次 JWKS。首次就拉不到时直接失败，拒绝“裸奔”。
func NewKeySet(ctx context.Context, discoveryURL string, ttl time.Duration, overrideJWKS string, logf func(string, ...any)) (*KeySet, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	hc := &http.Client{Timeout: 3 * time.Second}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("取 discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("取 discovery: HTTP %d", resp.StatusCode)
	}
	var d discoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("解析 discovery: %w", err)
	}
	if d.Issuer == "" || d.JWKSURI == "" {
		return nil, errors.New("discovery 缺 issuer 或 jwks_uri")
	}
	if overrideJWKS != "" {
		d.JWKSURI = overrideJWKS
	}

	ks := &KeySet{
		issuer:  d.Issuer,
		jwksURI: d.JWKSURI,
		client:  hc,
		ttl:     ttl,
		logf:    logf,
		keys:    map[string]*rsa.PublicKey{},
	}
	if err := ks.refresh(ctx, true); err != nil {
		return nil, fmt.Errorf("首次拉取 JWKS: %w", err)
	}
	return ks, nil
}

func (k *KeySet) Issuer() string { return k.issuer }

func (k *KeySet) Stats() (keys, fetches int, age time.Duration) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.keys), k.fetchCount, time.Since(k.fetched)
}

// refresh 拉取并替换缓存。失败时不改 fetched/keys，调用方可以继续用旧值。
func (k *KeySet) refresh(ctx context.Context, force bool) error {
	k.refreshMu.Lock()
	defer k.refreshMu.Unlock()

	k.mu.RLock()
	fresh := time.Since(k.fetched) < k.ttl
	jwksURI := k.jwksURI
	k.mu.RUnlock()
	if !force && fresh {
		return nil // 等锁期间别人已经刷过了
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return err
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var set jwksDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return fmt.Errorf("解析 JWKS: %w", err)
	}

	next := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, j := range set.Keys {
		// 只收 RSA 签名键：加密键（RSA-OAEP）不能拿来验签。
		if j.Kty != "RSA" || (j.Alg != "" && j.Alg != "RS256") || (j.Use != "" && j.Use != "sig") {
			continue
		}
		pub, err := rsaKey(j.N, j.E)
		if err != nil {
			continue // 单把坏键不拖垮整个集合
		}
		next[j.Kid] = pub
	}
	if len(next) == 0 {
		return errors.New("JWKS 里没有可用的 RS256 签名公钥")
	}

	k.mu.Lock()
	k.keys = next
	k.fetched = time.Now()
	k.fetchCount++
	k.mu.Unlock()
	return nil
}

func rsaKey(nB64, eB64 string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil || len(nb) == 0 {
		return nil, errors.New("bad n")
	}
	eb, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil || len(eb) == 0 || len(eb) > 4 {
		return nil, errors.New("bad e")
	}
	e := 0
	for _, b := range eb {
		e = e<<8 | int(b)
	}
	if e < 3 {
		return nil, errors.New("bad e")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}, nil
}

// key 先查本地缓存；未知 kid 才刷新，且刷新有 5 秒限速，避免伪造 kid 打爆 IdP。
func (k *KeySet) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if kid == "" {
		return nil, errors.New("令牌头没有 kid")
	}
	k.mu.RLock()
	pk, seen := k.keys[kid]
	fresh := time.Since(k.fetched) < k.ttl
	k.mu.RUnlock()

	if seen && fresh {
		return pk, nil
	}

	if !seen {
		if k.naive {
			return nil, fmt.Errorf("未知 kid %q（naive：只按 TTL 缓存，不刷新）", kid)
		}
		if !k.allowForced() {
			// 限速窗口内：别人可能已经刷新过，再看一眼。
			k.mu.RLock()
			pk, seen = k.keys[kid]
			k.mu.RUnlock()
			if seen {
				return pk, nil
			}
			return nil, fmt.Errorf("未知 kid %q，且刷新被限速", kid)
		}
		if err := k.refresh(ctx, true); err != nil {
			return nil, fmt.Errorf("未知 kid %q，强制刷新失败: %w", kid, err)
		}
		k.mu.RLock()
		pk, seen = k.keys[kid]
		k.mu.RUnlock()
		if !seen {
			return nil, fmt.Errorf("未知 kid %q，刷新后仍不存在", kid)
		}
		return pk, nil
	}

	// 已知 kid、缓存过期：尝试非强制刷新；失败就用旧键继续（stale-while-error）。
	if err := k.refresh(ctx, false); err != nil {
		k.logf("JWKS 刷新失败（%v），继续使用 %.0f 秒前的缓存", err, time.Since(k.fetched).Seconds())
		return pk, nil
	}
	k.mu.RLock()
	pk = k.keys[kid]
	k.mu.RUnlock()
	if pk == nil {
		return nil, fmt.Errorf("key %q 刷新后消失", kid)
	}
	return pk, nil
}

func (k *KeySet) setNaive() { k.mu.Lock(); k.naive = true; k.mu.Unlock() }

func (k *KeySet) allowForced() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if time.Since(k.lastForced) < 5*time.Second {
		return false
	}
	k.lastForced = time.Now()
	return true
}

// expireForDemo 只给演示用：把缓存人为置为过期，不改生产代码路径。
func (k *KeySet) expireForDemo() {
	k.mu.Lock()
	k.fetched = time.Now().Add(-2 * k.ttl)
	k.mu.Unlock()
}

// breakJWKSForDemo 只给演示用：把 jwks_uri 指向一个关闭的端口，模拟 IdP 的 JWKS 端点不可用。
func (k *KeySet) breakJWKSForDemo(uri string) {
	k.mu.Lock()
	k.jwksURI = uri
	k.mu.Unlock()
}
