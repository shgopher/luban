package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"charge425/gen"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const idemPrefix = "demo425:idem:"
const chargePrefix = "demo425:charges:"

// sleepCtx 用 select 等 timer，而不是裸 time.Sleep：
// 这样 ctx 一被取消就能立刻醒，才量得出“客户端放弃后下游还干了多久”。
func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ledger 是链路最下游的“账务”：它只认幂等键，不关心上游的 deadline 从哪来。
type ledger struct {
	chargev1.UnimplementedChargeServiceServer

	delay   time.Duration // 模拟一次扣款写库的耗时
	dbRetry int           // 内部“写库”最多尝试几次；三层重试场景用 3
	rdb     *redis.Client

	injectDBFail atomic.Bool // 由 metadata x-inject-db-fail: 1 打开
	dbCalls      atomic.Int64
	charges      atomic.Int64
	aborted      atomic.Int64
	lastApply    atomic.Int64 // 最后一次真正扣款完成的 unix nano
}

func (l *ledger) Charge(ctx context.Context, req *chargev1.ChargeRequest) (*chargev1.ChargeResponse, error) {
	if remain, ok := remainingBudget(ctx); ok {
		fmt.Printf("[ledger] 收到 Charge order=%s 剩余预算=%dms 幂等键=%q\n",
			req.OrderId, remain, req.IdempotencyKey)
	} else {
		fmt.Printf("[ledger] 收到 Charge order=%s 没有 deadline 幂等键=%q\n", req.OrderId, req.IdempotencyKey)
	}

	// 入站 metadata 里带 x-inject-db-fail，用来注入“写库全失败”。
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if v := md.Get("x-inject-db-fail"); len(v) > 0 && v[0] == "1" {
			l.injectDBFail.Store(true)
		}
	}

	if err := sleepCtx(ctx, l.delay); err != nil {
		l.aborted.Add(1)
		fmt.Printf("[ledger] 干活干到一半被 ctx 取消，未扣款：%v\n", err)
		return nil, status.FromContextError(err).Err()
	}

	// 幂等分支：空键 = 调用方不提供幂等保障，直接扣。
	if req.IdempotencyKey == "" {
		resp, err := l.apply(ctx, req, false)
		if err != nil {
			return nil, err
		}
		return resp, nil
	}

	rkey := idemPrefix + req.IdempotencyKey
	first, err := l.rdb.SetNX(ctx, rkey, "PENDING", 24*time.Hour).Result()
	if err != nil {
		return nil, status.Error(codes.Internal, "幂等表不可用: "+err.Error())
	}
	if !first {
		// 不是第一次：把第一次的结果原样返回，或者告诉调用方“正在处理”。
		v, err := l.rdb.Get(ctx, rkey).Result()
		if err != nil {
			return nil, status.Error(codes.Internal, "读幂等表失败: "+err.Error())
		}
		if v == "PENDING" {
			fmt.Printf("[ledger] 幂等键 %s 正在处理中，本次不重复扣款\n", req.IdempotencyKey)
			return nil, status.Error(codes.Aborted, "同一幂等键的请求正在处理，请稍后重试")
		}
		var cached chargev1.ChargeResponse
		if err := json.Unmarshal([]byte(v), &cached); err != nil {
			return nil, status.Error(codes.Internal, "幂等结果损坏")
		}
		cached.Duplicate = true
		cached.RemainingBudgetMs = remainingOrNeg(ctx)
		fmt.Printf("[ledger] 幂等键 %s 命中缓存，返回首次结果 charge_id=%s\n",
			req.IdempotencyKey, cached.ChargeId)
		return &cached, nil
	}

	resp, err := l.apply(ctx, req, false)
	if err != nil {
		// 扣款失败要释放占位，否则这个键会被“PENDING”卡 24 小时。
		l.rdb.Del(context.WithoutCancel(ctx), rkey)
		return nil, err
	}
	b, _ := json.Marshal(resp)
	l.rdb.Set(context.WithoutCancel(ctx), rkey, string(b), 24*time.Hour)
	fmt.Printf("[ledger] 幂等键 %s 首次扣款成功 charge_id=%s\n", req.IdempotencyKey, resp.ChargeId)
	return resp, nil
}

// apply 是“真正写库”。三层重试场景里，这一层自己也会重试 dbRetry 次。
func (l *ledger) apply(ctx context.Context, req *chargev1.ChargeRequest, duplicate bool) (*chargev1.ChargeResponse, error) {
	var lastErr error
	for i := 1; i <= l.dbRetry; i++ {
		l.dbCalls.Add(1)
		if l.injectDBFail.Load() {
			lastErr = status.Error(codes.Unavailable, "账务库连接失败（注入）")
			time.Sleep(2 * time.Millisecond)
			continue
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return nil, lastErr
	}

	n := l.charges.Add(1)
	id := fmt.Sprintf("ch_%s_%d", req.OrderId, n)
	l.rdb.Incr(context.WithoutCancel(ctx), chargePrefix+req.OrderId)
	l.lastApply.Store(time.Now().UnixNano())
	return &chargev1.ChargeResponse{
		ChargeId:          id,
		Duplicate:         duplicate,
		RemainingBudgetMs: remainingOrNeg(ctx),
	}, nil
}

// order 是链路中间的“订单服务”：先干自己的活，再把请求转给账务。
type order struct {
	chargev1.UnimplementedChargeServiceServer

	ledgerClient chargev1.ChargeServiceClient
	work         time.Duration
	ledgerBudget time.Duration
	propagate    atomic.Bool // true：把入站 ctx 原样往下传；false：自己新建 context.Background()
}

func (o *order) Charge(ctx context.Context, req *chargev1.ChargeRequest) (*chargev1.ChargeResponse, error) {
	if remain, ok := remainingBudget(ctx); ok {
		fmt.Printf("[order ] 收到请求 order=%s 剩余预算=%dms\n", req.OrderId, remain)
	}
	if err := sleepCtx(ctx, o.work); err != nil {
		fmt.Printf("[order ] 自己的活被取消：%v\n", err)
		return nil, status.FromContextError(err).Err()
	}

	var callCtx context.Context
	var cancel context.CancelFunc
	if o.propagate.Load() {
		callCtx = ctx
		fmt.Printf("[order ] 转发给账务：沿用入站 ctx，剩余预算=%dms\n", remainingOrNeg(ctx))
	} else {
		callCtx, cancel = context.WithTimeout(context.Background(), o.ledgerBudget)
		defer cancel()
		fmt.Printf("[order ] 转发给账务：新建 context.Background()+%v，账务看到的预算=%dms\n",
			o.ledgerBudget, remainingOrNeg(callCtx))
	}

	// 幂等键放在 metadata，而不是请求体字段：请求体可能被业务代码改写。
	if req.IdempotencyKey != "" {
		callCtx = metadata.AppendToOutgoingContext(callCtx, "x-idempotency-key", req.IdempotencyKey)
	}
	// 入站 metadata 不会自动转发，要显式往下带；生产上这类测试开关通常只在预发打开。
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if v := md.Get("x-inject-db-fail"); len(v) > 0 && v[0] == "1" {
			callCtx = metadata.AppendToOutgoingContext(callCtx, "x-inject-db-fail", "1")
		}
	}
	return o.ledgerClient.Charge(callCtx, req)
}

func remainingBudget(ctx context.Context) (int64, bool) {
	dl, ok := ctx.Deadline()
	if !ok {
		return 0, false
	}
	return int64(time.Until(dl).Milliseconds()), true
}

func remainingOrNeg(ctx context.Context) int64 {
	dl, ok := ctx.Deadline()
	if !ok {
		return -1
	}
	return int64(time.Until(dl).Milliseconds())
}
