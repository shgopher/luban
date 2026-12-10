package main

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"
)

// consumer 同时干三件事：
//  1. 用阻塞查询订阅实例列表，变更推送到本地
//  2. 注册中心不可用时，用最后一份成功的列表降级（stale-while-error）
//  3. 调用失败时做被动摘除（连续 3 次失败就雪藏一段时间），补健康检查的滞后
type consumer struct {
	api *consulAPI

	mu      sync.RWMutex
	list    []string
	index   uint64
	lastOK  time.Time
	served  bool      // 是否已经有过一次成功结果
	empty   int       // 连续收到空列表的次数
	lastErr time.Time // 上一次打 watch 失败日志的时间（限流）
	ejected map[string]time.Time
	fails   map[string]int
	hc      *http.Client
	logf    func(string, ...any)
}

func newConsumer(api *consulAPI, logf func(string, ...any)) *consumer {
	return &consumer{
		api:     api,
		ejected: map[string]time.Time{},
		fails:   map[string]int{},
		hc:      &http.Client{Timeout: 300 * time.Millisecond},
		logf:    logf,
	}
}

func (c *consumer) watch(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		start := time.Now()
		addrs, idx, err := c.api.passingList("order-api", c.index, 30*time.Second)
		if err != nil {
			// 关键：注册中心挂了不等于服务发现停了。留着最后一份列表，标记陈旧。
			c.mu.RLock()
			age := time.Since(c.lastOK)
			n := len(c.list)
			c.mu.RUnlock()
			if time.Since(c.lastErr) > 5*time.Second {
				c.logf("watch 失败（%v），继续用本地缓存：%d 个实例，已陈旧 %.0fs", err, n, age.Seconds())
				c.lastErr = time.Now()
			}
			c.index = 0 // 重连后 index 可能属于旧集群，必须归零做一次全量
			time.Sleep(2 * time.Second)
			continue
		}
		c.mu.Lock()
		changed := !equal(c.list, addrs)
		if changed && len(addrs) == 0 && len(c.list) > 0 {
			// 注册中心刚重启时可能短暂返回空列表；直接采信会把缓存清空，
			// 调用方瞬间"没有可用实例"。连收 3 次空才认。
			c.empty++
			if c.empty < 3 {
				c.logf("收到空列表，但本地还有 %d 个实例：先不采信（第 %d 次）", len(c.list), c.empty)
				changed = false
			}
		} else {
			c.empty = 0
		}
		if changed {
			c.list = addrs
		}
		c.index = idx
		c.lastOK = time.Now()
		c.served = true
		c.mu.Unlock()
		if changed {
			c.logf("订阅到新列表：%v（阻塞查询等了 %dms）", addrs, time.Since(start).Milliseconds())
		}
	}
}

// fresh 表示缓存是否在某时刻之后刷新过，用来区分"缓存里的旧值"和"注册中心恢复后重新拉到的新值"。
func (c *consumer) fresh(since time.Time) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastOK.After(since)
}

func (c *consumer) current() (list []string, staleFor time.Duration, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.list...), time.Since(c.lastOK), c.served
}

// pick 选出这一次调用该打的实例：跳过被熔断的，按顺序轮转。
func (c *consumer) pick(seq int) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var alive []string
	now := time.Now()
	for _, a := range c.list {
		if until, bad := c.ejected[a]; bad && now.Before(until) {
			continue
		}
		alive = append(alive, a)
	}
	if len(alive) == 0 {
		return ""
	}
	// 用调用序号轮转，保证同一份列表里每个实例都会被选到
	for i := 0; i < len(alive); i++ {
		cand := alive[(seq+i)%len(alive)]
		if until, bad := c.ejected[cand]; !bad || now.After(until) {
			return cand
		}
	}
	return alive[seq%len(alive)]
}

func (c *consumer) call(ctx context.Context, addr string) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/pay", nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *consumer) report(addr string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.fails[addr] = 0
		return
	}
	c.fails[addr]++
	if c.fails[addr] >= 3 {
		c.ejected[addr] = time.Now().Add(30 * time.Second)
		c.logf("被动摘除 %s：连续 %d 次失败，雪藏 30s", addr, c.fails[addr])
	}
}

func (c *consumer) injected() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []string
	now := time.Now()
	for a, until := range c.ejected {
		if now.Before(until) {
			out = append(out, a)
		}
	}
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
