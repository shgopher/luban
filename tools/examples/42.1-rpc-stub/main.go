package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	chargev1 "rpcstubdemo/gen"
)

// ---------- 统计「线上真实字节」的连接包装 ----------

type countingListener struct {
	net.Listener
	n *atomic.Int64
}

func (l countingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: c, n: l.n}, nil
}

type countingConn struct {
	net.Conn
	n *atomic.Int64
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func (c *countingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.n.Add(int64(n))
	return n, err
}

// ---------- 服务端：一个真实进程里的 ChargeService ----------

type chargeServer struct {
	chargev1.UnimplementedChargeServiceServer

	mu        sync.Mutex
	charges   map[string]*chargev1.ChargeReply // 幂等键 → 已经扣过的结果
	executed  map[string]int                   // 每个订单真正扣款几次
	flaky     map[string]int32                 // 每个 key 已经失败过几次
	slowSeen  chan error                       // 慢调用结束后，服务端看到的 ctx 状态
	requestID string                           // 服务端从 metadata 里取到的 trace/request id
}

func (s *chargeServer) Charge(ctx context.Context, req *chargev1.ChargeRequest) (*chargev1.ChargeReply, error) {
	if req.GetAmountCents() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.charges[req.GetIdempotencyKey()]; ok {
		cp := proto.Clone(r).(*chargev1.ChargeReply)
		cp.Deduped = true
		return cp, nil
	}
	s.executed[req.GetOrderId()]++
	r := &chargev1.ChargeReply{ChargeId: "ch_" + req.GetOrderId(), AmountCents: req.GetAmountCents()}
	s.charges[req.GetIdempotencyKey()] = r
	return r, nil
}

func (s *chargeServer) Slow(ctx context.Context, req *chargev1.SlowRequest) (*chargev1.SlowReply, error) {
	select {
	case <-time.After(time.Duration(req.GetMsleep()) * time.Millisecond):
	case <-ctx.Done():
	}
	s.slowSeen <- ctx.Err() // 把服务端看到的 ctx 状态交给 main 打印
	return nil, status.Error(codes.Canceled, "client canceled")
}

func (s *chargeServer) Flaky(_ context.Context, req *chargev1.FlakyRequest) (*chargev1.FlakyReply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flaky[req.GetKey()]++
	n := s.flaky[req.GetKey()]
	if n < 3 {
		return nil, status.Error(codes.Unavailable, "upstream connection reset")
	}
	return &chargev1.FlakyReply{AttemptOnServer: n}, nil
}

func (s *chargeServer) Echo(_ context.Context, req *chargev1.EchoRequest) (*chargev1.EchoReply, error) {
	return &chargev1.EchoReply{Size: int64(len(req.GetPayload()))}, nil
}

// ---------- 客户端：重试预算 + 错误分类拦截器 ----------

type retryBudget struct {
	mu    sync.Mutex
	spent int
	limit int
}

func (b *retryBudget) take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.spent >= b.limit {
		return false
	}
	b.spent++
	return true
}

type retryInterceptor struct {
	budget   *retryBudget
	attempts *atomic.Int32
}

func retryable(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable:
		return true
	case codes.ResourceExhausted:
		// 限流可以退避后重试；消息超过 max 重试多少次都一样，不能重试。
		return !strings.Contains(status.Convert(err).Message(), "larger than max")
	}
	return false
}

func (r *retryInterceptor) unary(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
	inv grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		r.attempts.Add(1)
		err = inv(ctx, method, req, reply, cc, opts...)
		if err == nil || !retryable(err) {
			return err
		}
		if attempt == 2 || !r.budget.take() {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 30 * time.Millisecond):
			// 退避放在下一次尝试前；真实实现还要加 jitter
		}
	}
	return err
}

func newServer() (*chargeServer, *grpc.Server) {
	srv := &chargeServer{
		charges:  map[string]*chargev1.ChargeReply{},
		executed: map[string]int{},
		flaky:    map[string]int32{},
		slowSeen: make(chan error, 1),
	}
	gs := grpc.NewServer(grpc.ChainUnaryInterceptor(
		func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			if md, ok := metadata.FromIncomingContext(ctx); ok {
				if v := md.Get("x-request-id"); len(v) > 0 {
					srv.mu.Lock()
					srv.requestID = v[0]
					srv.mu.Unlock()
				}
			}
			return handler(ctx, req)
		}))
	chargev1.RegisterChargeServiceServer(gs, srv)
	reflection.Register(gs) // grpcurl 这类泛化调用靠它拿 schema
	return srv, gs
}

func main() {
	serveAddr := flag.String("serve", "", "只启动服务端并监听该地址，供 grpcurl 做泛化调用")
	flag.Parse()
	if *serveAddr != "" {
		lis, err := net.Listen("tcp", *serveAddr)
		if err != nil {
			log.Fatal(err)
		}
		_, gs := newServer()
		fmt.Printf("listening on %s（Ctrl-C 退出）\n", lis.Addr())
		log.Fatal(gs.Serve(lis))
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	wire := &atomic.Int64{}
	srv, gs := newServer()
	go func() { log.Fatal(gs.Serve(countingListener{Listener: lis, n: wire})) }()
	defer gs.Stop()

	attempts := &atomic.Int32{}
	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor((&retryInterceptor{budget: &retryBudget{limit: 5}, attempts: attempts}).unary),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	cli := chargev1.NewChargeServiceClient(conn)

	// 预热：把 HTTP/2 握手、SETTINGS 帧算在计时之外
	if _, err := cli.Charge(context.Background(), &chargev1.ChargeRequest{OrderId: "warm", AmountCents: 1, IdempotencyKey: "warm"}); err != nil {
		log.Fatal(err)
	}

	fmt.Println("== ① 生成 Stub 的真实调用 ==")
	req := &chargev1.ChargeRequest{OrderId: "order-1", AmountCents: 1999, IdempotencyKey: "idem-1"}
	start := time.Now()
	rep, err := cli.Charge(context.Background(), req)
	if err != nil {
		log.Fatal(err)
	}
	cost := time.Since(start)
	fmt.Printf("Charge(order-1, 1999) → charge_id=%s amount=%d deduped=%v\n", rep.GetChargeId(), rep.GetAmountCents(), rep.GetDeduped())
	fmt.Printf("单次耗时：%.2f ms\n", float64(cost.Microseconds())/1000)

	const n = 200
	before := wire.Load()
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("idem-wire-%d", i)
		if _, err := cli.Charge(context.Background(), &chargev1.ChargeRequest{OrderId: "w", AmountCents: 1, IdempotencyKey: key}); err != nil {
			log.Fatal(err)
		}
	}
	perCall := float64(wire.Load()-before) / n
	reqBytes, _ := proto.Marshal(req)
	repBytes, _ := proto.Marshal(rep)
	fmt.Printf("线上字节：%d 次共 %d B → 每次 %.0f B；protobuf 载荷 请求 %d B + 响应 %d B\n",
		n, wire.Load()-before, perCall, len(reqBytes), len(repBytes))
	fmt.Printf("每次调用的固定开销约 %.0f B（HTTP/2 帧头 + HPACK 头 + gRPC 5 B 消息头）\n", perCall-float64(len(reqBytes)+len(repBytes)))

	fmt.Println("\n== ② 同一个对象：protobuf vs JSON ==")
	js, _ := json.Marshal(chargev1.ChargeRequest{OrderId: "order-1", AmountCents: 1999, IdempotencyKey: "idem-1"})
	fmt.Printf("protobuf %d B；JSON %d B（%.1f 倍）\n", len(reqBytes), len(js), float64(len(js))/float64(len(reqBytes)))
	fmt.Printf("JSON：%s\n", js)

	fmt.Println("\n== ③ deadline 传播：客户端 100ms，服务端睡 300ms ==")
	dctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	start = time.Now()
	_, err = cli.Slow(dctx, &chargev1.SlowRequest{Msleep: 300})
	cancel()
	fmt.Printf("client err：%v（耗时 %.0f ms）\n", err, float64(time.Since(start).Microseconds())/1000)
	select {
	case se := <-srv.slowSeen:
		fmt.Printf("server 侧 ctx.Err()：%v\n", se)
	case <-time.After(time.Second):
		fmt.Println("server 侧 ctx.Err()：未收到（说明取消没有传到服务端）")
	}

	fmt.Println("\n== ④ 重试 + 预算：服务端前 2 次返回 Unavailable ==")
	attempts.Store(0)
	start = time.Now()
	fr, err := cli.Flaky(context.Background(), &chargev1.FlakyRequest{Key: "flaky-1"})
	fmt.Printf("client 共尝试 %d 次，最终 err=%v，attempt_on_server=%d（耗时 %.0f ms）\n",
		attempts.Load(), err, fr.GetAttemptOnServer(), float64(time.Since(start).Microseconds())/1000)
	attempts.Store(0)
	_, err = cli.Charge(context.Background(), &chargev1.ChargeRequest{OrderId: "order-x", AmountCents: 0, IdempotencyKey: "idem-x"})
	fmt.Printf("不可重试错误（InvalidArgument）：client 只尝试 %d 次 → %v\n", attempts.Load(), err)

	fmt.Println("\n== ⑤ 幂等键：同一个 key 调 2 次 ==")
	r1, _ := cli.Charge(context.Background(), &chargev1.ChargeRequest{OrderId: "order-2", AmountCents: 500, IdempotencyKey: "idem-2"})
	r2, _ := cli.Charge(context.Background(), &chargev1.ChargeRequest{OrderId: "order-2", AmountCents: 500, IdempotencyKey: "idem-2"})
	fmt.Printf("第 1 次 deduped=%v charge_id=%s；第 2 次 deduped=%v charge_id=%s；服务端真正扣款 %d 次\n",
		r1.GetDeduped(), r1.GetChargeId(), r2.GetDeduped(), r2.GetChargeId(), srv.executed["order-2"])

	fmt.Println("\n== ⑥ 默认 4 MiB 收包上限：发 5 MiB ==")
	attempts.Store(0)
	_, err = cli.Echo(context.Background(), &chargev1.EchoRequest{Payload: make([]byte, 5<<20)})
	fmt.Printf("client 尝试 %d 次（消息超限被归为不可重试）\n", attempts.Load())
	fmt.Printf("err：%v\n", err)
	if st, ok := status.FromError(err); ok {
		fmt.Printf("code=%v（这是服务端默认 4 MiB 收包上限的保护，不是网络错误）\n", st.Code())
	}

	fmt.Println("\n== ⑦ 可观测：request id 跟着 metadata 进到服务端 ==")
	octx := metadata.AppendToOutgoingContext(context.Background(), "x-request-id", "req-7f3a")
	if _, err := cli.Charge(octx, &chargev1.ChargeRequest{OrderId: "order-3", AmountCents: 100, IdempotencyKey: "idem-3"}); err != nil {
		log.Fatal(err)
	}
	srv.mu.Lock()
	fmt.Printf("server 侧读到的 x-request-id：%s\n", srv.requestID)
	srv.mu.Unlock()

	fmt.Println("\n== ⑧ 服务端视角的连接级统计 ==")
	fmt.Printf("上述全部调用共用 1 条 TCP 连接，累计线上字节 %d B\n", wire.Load())
}
