package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"charge425/gen"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var redisAddr = flag.String("redis", "127.0.0.1:6390", "本地 Redis 地址（本示例只写 demo425: 前缀的键）")

func main() {
	flag.Parse()

	rdb := redis.NewClient(&redis.Options{Addr: *redisAddr})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if err := rdb.Ping(ctx).Err(); err != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "连不上 Redis %s：%v\n先起一个临时实例：redis-server --port 6390 --save '' --appendonly no\n", *redisAddr, err)
		os.Exit(1)
	}
	cancel()

	fmt.Println("=== 场景 1：每跳自己新建 ctx，不传播 deadline ===")
	runDeadline(rdb, false)

	fmt.Println("\n=== 场景 2：deadline 随 ctx 传播 ===")
	runDeadline(rdb, true)

	fmt.Println("\n=== 场景 3：幂等键端到端（真实 gRPC metadata + Redis）===")
	runIdempotency(rdb)

	fmt.Println("\n=== 场景 4：重试放在几层，决定放大几倍 ===")
	runAmplification(rdb, 3, 1, 1) // 只在最外层重试
	runAmplification(rdb, 3, 3, 3) // 三层各重试

	fmt.Println("\n=== 场景 5：重试占比上限（ratio=0.1）===")
	runRatioLimiter()
}

type fleet struct {
	ledger    *ledger
	order     *order
	ledgerSrv *grpc.Server
	orderSrv  *grpc.Server
	orderAddr string
}

// startFleet 在同进程里起两个真实 gRPC 服务：order -> ledger，走 127.0.0.1 回环 TCP。
func startFleet(rdb *redis.Client, ledgerDelay time.Duration, dbRetry int,
	orderWork, ledgerBudget time.Duration, orderAttempts int, propagate bool) *fleet {

	l := &ledger{delay: ledgerDelay, dbRetry: dbRetry, rdb: rdb}
	lSrv, lAddr := serve(l)
	lConn := dial(lAddr, orderAttempts)
	o := &order{
		ledgerClient: chargev1.NewChargeServiceClient(lConn),
		work:         orderWork,
		ledgerBudget: ledgerBudget,
	}
	o.propagate.Store(propagate)
	oSrv, oAddr := serve(o)
	return &fleet{ledger: l, order: o, ledgerSrv: lSrv, orderSrv: oSrv, orderAddr: oAddr}
}

func (f *fleet) stop() {
	f.orderSrv.Stop()
	f.ledgerSrv.Stop()
}

func serve(impl chargev1.ChargeServiceServer) (*grpc.Server, string) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	s := grpc.NewServer()
	chargev1.RegisterChargeServiceServer(s, impl)
	go func() { _ = s.Serve(lis) }()
	return s, lis.Addr().String()
}

func dial(addr string, attempts int) *grpc.ClientConn {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(retryUnary(attempts)),
	)
	if err != nil {
		panic(err)
	}
	return conn
}

func runDeadline(rdb *redis.Client, propagate bool) {
	f := startFleet(rdb, 200*time.Millisecond, 1, 100*time.Millisecond, 300*time.Millisecond, 1, propagate)
	defer f.stop()

	conn := dial(f.orderAddr, 1)
	defer conn.Close()
	cli := chargev1.NewChargeServiceClient(conn)

	// 客户端愿意等 250ms；order 自己干 100ms；ledger 干 200ms。
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	resp, err := cli.Charge(ctx, &chargev1.ChargeRequest{OrderId: "order-1", AmountCents: 1999})
	clientReturn := time.Now()
	elapsed := clientReturn.Sub(start)

	// 等一等，让“没有跟着取消”的那条链路跑完，才能量出白干了多久。
	time.Sleep(200 * time.Millisecond)

	applied := f.ledger.lastApply.Load()
	waste := int64(0)
	if applied > 0 {
		waste = (applied - clientReturn.UnixNano()) / int64(time.Millisecond)
		if waste < 0 {
			waste = 0
		}
	}

	code := "OK"
	if err != nil {
		code = status.Code(err).String()
	} else {
		fmt.Printf("[client] 返回 charge_id=%s 剩余预算=%dms\n", resp.ChargeId, resp.RemainingBudgetMs)
	}
	fmt.Printf("[client] deadline=250ms 实际耗时=%dms 返回码=%s\n", elapsed.Milliseconds(), code)
	fmt.Printf("[结果] 账务实际扣款=%d 次，被取消=%d 次，客户端放弃后账务又跑了=%dms\n\n",
		f.ledger.charges.Load(), f.ledger.aborted.Load(), waste)
}

func runIdempotency(rdb *redis.Client) {
	ctx := context.Background()
	// 只清本示例的键，不动别的库。
	for _, k := range []string{"order-100", "order-200"} {
		rdb.Del(ctx, idemPrefix+"idem-"+k)
		rdb.Del(ctx, chargePrefix+k)
	}

	f := startFleet(rdb, 20*time.Millisecond, 1, 0, 500*time.Millisecond, 1, true)
	defer f.stop()
	conn := dial(f.orderAddr, 1)
	defer conn.Close()
	cli := chargev1.NewChargeServiceClient(conn)

	fmt.Println("-- 同一个幂等键调用 3 次（模拟“超时后客户端重试”，网络其实成功了）--")
	for i := 1; i <= 3; i++ {
		callCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		resp, err := cli.Charge(callCtx, &chargev1.ChargeRequest{
			OrderId: "order-100", AmountCents: 1999, IdempotencyKey: "idem-order-100",
		})
		cancel()
		if err != nil {
			fmt.Printf("  第 %d 次：错误 %v\n", i, err)
			continue
		}
		fmt.Printf("  第 %d 次：charge_id=%s duplicate=%v\n", i, resp.ChargeId, resp.Duplicate)
	}
	ttl, _ := rdb.TTL(ctx, idemPrefix+"idem-order-100").Result()
	fmt.Printf("  账务真实扣款次数=%d，幂等键 TTL=%v\n", f.ledger.charges.Load(), ttl.Round(time.Second))

	fmt.Println("-- 不带幂等键调用 3 次（同一个业务操作，重试变成真扣 3 次）--")
	f.ledger.charges.Store(0)
	rdb.Del(ctx, chargePrefix+"order-200")
	for i := 1; i <= 3; i++ {
		callCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		resp, err := cli.Charge(callCtx, &chargev1.ChargeRequest{
			OrderId: "order-200", AmountCents: 1999,
		})
		cancel()
		if err != nil {
			fmt.Printf("  第 %d 次：错误 %v\n", i, err)
			continue
		}
		fmt.Printf("  第 %d 次：charge_id=%s duplicate=%v\n", i, resp.ChargeId, resp.Duplicate)
	}
	fmt.Printf("  账务真实扣款次数=%d\n", f.ledger.charges.Load())
}

func runAmplification(rdb *redis.Client, clientAttempts, orderAttempts, dbAttempts int) {
	f := startFleet(rdb, 0, dbAttempts, 0, 500*time.Millisecond, orderAttempts, true)
	defer f.stop()

	conn := dial(f.orderAddr, clientAttempts)
	defer conn.Close()
	cli := chargev1.NewChargeServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-inject-db-fail", "1")

	_, err := cli.Charge(ctx, &chargev1.ChargeRequest{OrderId: "order-500", AmountCents: 1999, IdempotencyKey: "idem-500"})
	code := "OK"
	if err != nil {
		code = status.Code(err).String()
	}
	fmt.Printf("  client=%d 次 × order→ledger=%d 次 × ledger→DB=%d 次 → DB 实际被调用 %d 次（返回 %s）\n",
		clientAttempts, orderAttempts, dbAttempts, f.ledger.dbCalls.Load(), code)
}

func runRatioLimiter() {
	l := newRatioLimiter(0.1, 10*time.Second)
	initial := 1000
	for i := 0; i < initial; i++ {
		l.recordInitial()
	}
	allowed := 0
	for l.allowRetry() {
		allowed++
	}
	total := initial + allowed
	fmt.Printf("  初始 %d 次请求，ratio=0.1：放行重试 %d 次\n", initial, allowed)
	fmt.Printf("  校验：%d/%d = %.4f < 0.1；再多一次 %.4f 就超线\n",
		allowed, total, float64(allowed)/float64(total),
		float64(allowed+1)/float64(total+1))
}
