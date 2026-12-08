package main

import (
	"context"
	"errors"
	"sync"
)

// Fetcher 是上下游共用的接口。代理和装饰器都不改它。
type Fetcher interface {
	Get(ctx context.Context, key string) (string, error)
}

var errForbidden = errors.New("proxy: 无权访问")

// staticSource 假装是下游：第一次成功，带开关让它失败；同时记录被调用了几次。
type staticSource struct {
	m     map[string]string
	fail  bool
	calls int
}

func (s *staticSource) Get(ctx context.Context, key string) (string, error) {
	s.calls++
	if s.fail {
		return "", errors.New("downstream: connection reset")
	}
	return s.m[key], nil
}

// silentCache 是「坏代理」：缓存 + 把下游错误吞成空值。
// 调用方分不出「没有这个 key」和「下游挂了」。
type silentCache struct {
	next Fetcher
	m    map[string]string
}

func (p *silentCache) Get(ctx context.Context, key string) (string, error) {
	if v, ok := p.m[key]; ok {
		return v, nil
	}
	v, err := p.next.Get(ctx, key)
	if err != nil {
		return "", nil // 这里就是事故现场：错误被换成了「成功但空」
	}
	p.m[key] = v
	return v, nil
}

// cachingProxy 是「好代理」：命中就短路，没命中才打下游，错误原样透传。
type cachingProxy struct {
	next Fetcher
	mu   sync.Mutex
	m    map[string]string
	hits int
	miss int
}

func newCachingProxy(next Fetcher) *cachingProxy {
	return &cachingProxy{next: next, m: map[string]string{}}
}

func (p *cachingProxy) Get(ctx context.Context, key string) (string, error) {
	p.mu.Lock()
	if v, ok := p.m[key]; ok {
		p.hits++
		p.mu.Unlock()
		return v, nil
	}
	p.mu.Unlock()

	v, err := p.next.Get(ctx, key)
	if err != nil {
		return "", err // 不吞错：代理可以拒绝，但不能伪装
	}
	p.mu.Lock()
	p.m[key] = v
	p.miss++
	p.mu.Unlock()
	return v, nil
}

// authProxy 是另一种代理：它自己拒绝，根本不往下游走。
type authProxy struct {
	next Fetcher
	user string
}

func (p *authProxy) Get(ctx context.Context, key string) (string, error) {
	if p.user == "guest" {
		return "", errForbidden
	}
	return p.next.Get(ctx, key)
}
