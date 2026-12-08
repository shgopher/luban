// 35.5 超时、重试与退避 的配套演示。
// 三件事：① 受剩余预算与重试预算约束的重试器真跑一遍；
//
//	② 1000 个客户端同时失败，三种退避下的重试峰值（虚拟时钟，不 sleep）；
//	③ 下游 50% 失败时，重试预算令牌桶多快耗尽。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand"
	"sort"
	"time"
)

// 只有「可重试」的错误才值得再试；400 这类业务错误重试一万次也不会变对。
var errUnavailable = errors.New("503 下游不可用")

// retryBudget 是客户端共享的重试预算：成功请求按比例补令牌，每次重试消耗 1 个。
// 故障时成功变少 → 令牌耗尽 → 所有调用方一起停止重试，而不是一起放大流量。
type retryBudget struct {
	tokens     float64
	max        float64
	perSuccess float64
}

func newBudget(max, perSuccess float64) *retryBudget {
	return &retryBudget{tokens: max, max: max, perSuccess: perSuccess}
}

// 令牌是浮点数：0.5 再加 5 次 0.1 会得到 0.9999999999999999，
// 直接和 1 比会白白少一次重试，所以留一个 epsilon。
func (b *retryBudget) allow() bool { return b.tokens >= 1-1e-9 }
func (b *retryBudget) take()       { b.tokens = max(0, b.tokens-1) }
func (b *retryBudget) onSuccess()  { b.tokens = min(b.max, b.tokens+b.perSuccess) }

func retryable(err error) bool { return errors.Is(err, errUnavailable) }

type policy struct {
	maxAttempts int
	base, cap   time.Duration
	minCall     time.Duration // 一次调用至少要留的时间，留不够就不重试
	budget      *retryBudget
	rnd         *rand.Rand
}

// Do 在 ctx 的剩余预算内重试 fn，退避 = 指数 + full jitter。
func (p *policy) Do(ctx context.Context, fn func(context.Context) error) error {
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			p.budget.onSuccess()
			return nil
		}
		// 不可重试 / 次数用完 / 已被调用方取消 → 立刻返回，不再浪费预算
		if !retryable(err) || attempt >= p.maxAttempts || ctx.Err() != nil {
			return err
		}
		if !p.budget.allow() {
			return fmt.Errorf("%w（重试预算耗尽）", err)
		}
		// 指数退避 + full jitter：在 [0, backoff) 内均匀取值，避免所有客户端同一刻重试
		backoff := p.base << (attempt - 1)
		if backoff > p.cap || backoff <= 0 {
			backoff = p.cap
		}
		wait := time.Duration(p.rnd.Int63n(int64(backoff)))
		// 关键：剩余预算装不下「等待 + 再调一次」，就别等——等了也必然超时
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < wait+p.minCall {
			return fmt.Errorf("%w（剩余预算不够再调一次，停止重试）", err)
		}
		p.budget.take()
		fmt.Printf("    attempt %d 失败(%v)，退避 %3dms\n", attempt, err, wait.Milliseconds())
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ---------- ② 重试风暴仿真（虚拟时钟，不 sleep） ----------

// simulate 返回：总重试次数、100ms 分桶后的峰值、以及最晚一次重试的时刻(ms)。
// 每种策略用自己的随机源，保证单独跑和一起跑结果一致。
func simulate(strategy string, clients int, seed int64) (int, int, int64, map[int64]int) {
	const base, capBackoff = 1000, 30000 // ms
	rnd := rand.New(rand.NewSource(seed))
	bins := map[int64]int{}
	totalRetries := 0
	var last int64
	for i := 0; i < clients; i++ {
		var at int64
		backoff := int64(base)
		for r := 0; r < 4; r++ { // 最多重试 4 次
			var wait int64
			switch strategy {
			case "固定 1s":
				wait = 1000
			case "指数退避":
				wait = backoff
			case "指数+full jitter":
				wait = rnd.Int63n(backoff)
			}
			backoff *= 2
			if backoff > capBackoff {
				backoff = capBackoff
			}
			at += wait
			bins[at/100*100]++ // 每 100ms 一桶
			totalRetries++
			if at > last {
				last = at
			}
		}
	}
	peak := 0
	for _, c := range bins {
		if c > peak {
			peak = c
		}
	}
	return totalRetries, peak, last, bins
}

// ---------- ③ 重试预算耗尽有多快 ----------

// budgetDrain 按 10ms 一拍模拟：每拍 10 个请求，失败的那部分都想重试。
// 返回令牌第一次不足 1 的时刻(ms) 与被拒绝的重试次数。
func budgetDrain(failRate float64, budget *retryBudget, ticks int) (int64, int) {
	const perTick = 10
	rejected := 0
	for t := 0; t < ticks; t++ {
		fails := int(float64(perTick) * failRate)
		oks := perTick - fails
		for i := 0; i < oks; i++ {
			budget.onSuccess() // 成功请求补令牌
		}
		for i := 0; i < fails; i++ {
			if !budget.allow() {
				rejected++
				continue
			}
			budget.take()
		}
		if rejected > 0 {
			return int64(t+1) * 10, rejected
		}
	}
	return -1, rejected
}

func main() {
	csv := flag.Bool("csv", false, "把三种策略的 100ms 分桶计数输出成 CSV（给 make-figures.py 用）")
	flag.Parse()
	if *csv {
		fmt.Println("strategy,bucket_ms,count")
		for _, s := range []string{"固定 1s", "指数退避", "指数+full jitter"} {
			_, _, _, bins := simulate(s, 1000, 42)
			var ts []int64
			for t := range bins {
				ts = append(ts, t)
			}
			sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
			for _, t := range ts {
				fmt.Printf("%s,%d,%d\n", s, t, bins[t])
			}
		}
		return
	}

	fmt.Println("① 截止时间传播（入口预算 250ms，单次调用 60ms，下游持续 503）")
	budget := newBudget(10, 0.1)
	p := &policy{maxAttempts: 5, base: 20 * time.Millisecond, cap: 200 * time.Millisecond,
		minCall: 60 * time.Millisecond, budget: budget, rnd: rand.New(rand.NewSource(7))}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	calls := 0
	err := p.Do(ctx, func(ctx context.Context) error {
		calls++
		time.Sleep(60 * time.Millisecond)
		return errUnavailable
	})
	fmt.Printf("    结果：%v，共发起 %d 次调用，预算剩余令牌 %.1f\n\n", err, calls, budget.tokens)

	fmt.Println("② 1000 个客户端同一刻失败，各重试 4 次：100ms 内的重试峰值")
	for _, s := range []string{"固定 1s", "指数退避", "指数+full jitter"} {
		total, peak, last, _ := simulate(s, 1000, 42)
		fmt.Printf("    %-16s 总重试 %d 次，峰值 %4d 次/100ms，末次重试在 %5.1fs\n",
			s, total, peak, float64(last)/1000)
	}

	fmt.Println("\n③ 下游 50% 失败，入口 1000 QPS，maxTokens=10 / tokenRatio=0.1")
	ex := newBudget(10, 0.1)
	at, rejected := budgetDrain(0.5, ex, 1000)
	fmt.Printf("    每 10ms 10 个请求：5 个成功补 0.5 个令牌，5 个失败各花 1 个\n")
	fmt.Printf("    第 %dms 令牌见底，本拍到此刻已拒绝 %d 个重试，剩余令牌 %.1f\n", at, rejected, ex.tokens)
}
