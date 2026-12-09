package main

import (
	"context"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// retryUnary 是最小可用的“只在一层重试”拦截器：
// 只重试 Unavailable / ResourceExhausted，退避固定 2ms，最多 maxAttempts 次。
// 生产上还要加抖动、重试预算和幂等判断，这里只保留能跑的部分。
func retryUnary(maxAttempts int) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any,
		cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		var lastErr error
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			lastErr = invoker(ctx, method, req, reply, cc, opts...)
			if lastErr == nil {
				return nil
			}
			if ctx.Err() != nil {
				return lastErr // deadline 已到，重试没有预算
			}
			switch status.Code(lastErr) {
			case codes.Unavailable, codes.ResourceExhausted:
				// 可重试
			default:
				return lastErr // 其它错误重试也不会变好
			}
			if attempt < maxAttempts {
				select {
				case <-time.After(2 * time.Millisecond):
				case <-ctx.Done():
					return lastErr
				}
			}
		}
		return lastErr
	}
}

// ratioLimiter 控制“重试数 / 总尝试数”的上限，防止单请求合规、全局失控。
// 分母是总尝试数（初始 + 重试），不是初始请求数。
type ratioLimiter struct {
	mu     sync.Mutex
	total  int64 // 已放行的尝试数（初始 + 重试）
	retry  int64 // 其中重试的次数
	ratio  float64
	window time.Duration
	start  time.Time
}

func newRatioLimiter(ratio float64, window time.Duration) *ratioLimiter {
	return &ratioLimiter{ratio: ratio, window: window, start: time.Now()}
}

// recordInitial 记录一次“初始请求”。
func (l *ratioLimiter) recordInitial() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll()
	l.total++
}

// allowRetry 在“准备重试”时调用；返回 false 表示这次重试被刹车。
func (l *ratioLimiter) allowRetry() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll()
	if float64(l.retry+1)/float64(l.total+1) >= l.ratio {
		return false
	}
	l.total++
	l.retry++
	return true
}

func (l *ratioLimiter) roll() {
	if now := time.Now(); now.Sub(l.start) >= l.window {
		l.start = now
		l.total, l.retry = 0, 0
	}
}
