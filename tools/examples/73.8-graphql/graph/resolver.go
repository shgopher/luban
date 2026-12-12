package graph

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require
// here.

import (
	"sync"
	"time"
)

// Resolver 携带演示用的下游计数器与模式开关。
type Resolver struct {
	mu sync.Mutex

	DownCalls int // 「下游」被调用的总次数（模拟用户服务 / 数据库）

	// PreloadUsers = true 时，orders resolver 一次性把下单人批量取回
	// （等价于 DataLoader 的批量合并）；false 时走字段级 resolver，逐条调用 → N+1。
	PreloadUsers bool

	UserLatencyMs int // 每次「下游」调用的模拟延迟
}

// CallDown 模拟一次下游调用（用户服务 / 数据库）。
func (r *Resolver) CallDown() {
	r.mu.Lock()
	r.DownCalls++
	lat := r.UserLatencyMs
	r.mu.Unlock()
	if lat > 0 {
		time.Sleep(time.Duration(lat) * time.Millisecond)
	}
}

// ResetCalls 清零计数器。
func (r *Resolver) ResetCalls() {
	r.mu.Lock()
	r.DownCalls = 0
	r.mu.Unlock()
}

// Calls 取当前计数。
func (r *Resolver) Calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.DownCalls
}
