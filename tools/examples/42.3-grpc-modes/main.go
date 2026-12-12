// 42.3 gRPC 四种模式 / 流控 / 拦截器的生产版示例。
// 所有 RPC 都走真实 TCP 上的 HTTP/2，没有内存仿真。
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	flowv1 "grpcdemoflow/gen"
)

const (
	maxChunksPerStream = 50
	demoToken          = "demo"
)

var (
	// 服务端每成功 Send 一条，就累加线上字节数（gRPC 5 字节消息头 + protobuf 消息）。
	downloadSentBytes atomic.Int64
	// 客户端每成功 Recv 一条，就累加同一口径的字节数。
	downloadRecvBytes atomic.Int64
	downloadFirstSend atomic.Int64
	downloadLastSend  atomic.Int64
)

type flowServer struct {
	flowv1.UnimplementedFlowServiceServer
}

func chunkWireSize(c *flowv1.Chunk) int64 {
	return int64(5 + proto.Size(c))
}

func (s *flowServer) Ping(_ context.Context, req *flowv1.PingRequest) (*flowv1.PingReply, error) {
	return &flowv1.PingReply{Pong: fmt.Sprintf("pong seq=%d", req.GetSeq())}, nil
}

func (s *flowServer) Download(req *flowv1.DownloadRequest, stream flowv1.FlowService_DownloadServer) error {
	payload := bytes.Repeat([]byte{'x'}, int(req.GetSize()))
	downloadFirstSend.Store(time.Now().UnixNano())
	for i := int32(0); i < req.GetCount(); i++ {
		chunk := &flowv1.Chunk{Seq: i, Payload: payload}
		if err := stream.Send(chunk); err != nil {
			return err
		}
		downloadSentBytes.Add(chunkWireSize(chunk))
		downloadLastSend.Store(time.Now().UnixNano())
	}
	return nil
}

func (s *flowServer) Upload(stream flowv1.FlowService_UploadServer) error {
	var count int32
	var total int64
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&flowv1.UploadReply{Count: count, Bytes: total})
		}
		if err != nil {
			return err
		}
		count++
		if count > maxChunksPerStream {
			return status.Errorf(codes.ResourceExhausted,
				"too many chunks in one stream (limit %d)", maxChunksPerStream)
		}
		total += int64(len(chunk.GetPayload()))
	}
}

func (s *flowServer) Chat(stream flowv1.FlowService_ChatServer) error {
	var n int32
	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		n++
		if err := stream.Send(&flowv1.ChatMessage{
			Text: fmt.Sprintf("echo#%d:%s", n, msg.GetText()),
		}); err != nil {
			return err
		}
	}
}

func (s *flowServer) Burst(_ context.Context, req *flowv1.BurstRequest) (*flowv1.BurstReply, error) {
	return &flowv1.BurstReply{Bytes: int64(len(req.GetPayload()))}, nil
}

// 每个服务端一套独立的拦截器与计数器，用来对照“顺序对 / 顺序错”。
type interceptorSet struct {
	label        string
	metricsCalls atomic.Int64
	handlerCalls atomic.Int64
}

func tokenOK(ctx context.Context) bool {
	md, _ := metadata.FromIncomingContext(ctx)
	vals := md.Get("x-token")
	return len(vals) > 0 && vals[0] == demoToken
}

// 反射接口给 grpcurl 列方法用，生产上通常单独放行或走 mTLS，这里按调试口放行。
func isReflection(method string) bool {
	return method == "/grpc.reflection.v1.ServerReflection/ServerReflectionInfo" ||
		method == "/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo"
}

func (s *interceptorSet) authUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	fmt.Println("  auth     进入")
	defer fmt.Println("  auth     退出")
	if !isReflection(info.FullMethod) && !tokenOK(ctx) {
		return nil, status.Error(codes.Unauthenticated, "missing x-token")
	}
	return handler(ctx, req)
}

func (s *interceptorSet) limitUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	fmt.Println("  limit    进入")
	defer fmt.Println("  limit    退出")
	return handler(ctx, req)
}

func (s *interceptorSet) metricsUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	fmt.Println("  metrics  进入")
	defer fmt.Println("  metrics  退出")
	s.metricsCalls.Add(1)
	return handler(ctx, req)
}

func (s *interceptorSet) countUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	s.handlerCalls.Add(1)
	return handler(ctx, req)
}

type countedStream struct {
	grpc.ServerStream
	recv int
	send int
}

func (c *countedStream) RecvMsg(m any) error {
	err := c.ServerStream.RecvMsg(m)
	if err == nil {
		c.recv++
	}
	return err
}

func (c *countedStream) SendMsg(m any) error {
	err := c.ServerStream.SendMsg(m)
	if err == nil {
		c.send++
	}
	return err
}

func (s *interceptorSet) authStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo,
	handler grpc.StreamHandler) error {
	fmt.Println("  auth     进入(stream)")
	defer fmt.Println("  auth     退出(stream)")
	if !isReflection(info.FullMethod) && !tokenOK(ss.Context()) {
		return status.Error(codes.Unauthenticated, "missing x-token")
	}
	return handler(srv, ss)
}

func (s *interceptorSet) limitStream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo,
	handler grpc.StreamHandler) error {
	fmt.Println("  limit    进入(stream)")
	defer fmt.Println("  limit    退出(stream)")
	return handler(srv, ss)
}

func (s *interceptorSet) metricsStream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo,
	handler grpc.StreamHandler) error {
	fmt.Println("  metrics  进入(stream)")
	defer fmt.Println("  metrics  退出(stream)")
	s.metricsCalls.Add(1)
	cs := &countedStream{ServerStream: ss}
	err := handler(srv, cs)
	fmt.Printf("  metrics  统计：recv=%d send=%d\n", cs.recv, cs.send)
	return err
}

func (s *interceptorSet) countStream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo,
	handler grpc.StreamHandler) error {
	s.handlerCalls.Add(1)
	return handler(srv, ss)
}

func startServer(addr string, opts ...grpc.ServerOption) (net.Listener, *grpc.Server) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		panic(err)
	}
	srv := grpc.NewServer(opts...)
	flowv1.RegisterFlowServiceServer(srv, &flowServer{})
	reflection.Register(srv)
	go func() {
		if err := srv.Serve(lis); err != nil {
			panic(err)
		}
	}()
	return lis, srv
}

func ctxWithToken() context.Context {
	return metadata.AppendToOutgoingContext(context.Background(), "x-token", demoToken)
}

func dial(addr string, opts ...grpc.DialOption) *grpc.ClientConn {
	base := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	conn, err := grpc.NewClient(addr, append(base, opts...)...)
	if err != nil {
		panic(err)
	}
	return conn
}

// ① 四种模式：全部走真实网络调用。
func fourModes(addr string) {
	conn := dial(addr)
	defer conn.Close()
	cli := flowv1.NewFlowServiceClient(conn)
	ctx := ctxWithToken()

	fmt.Println("== ① 四种模式：同一份 FlowService，四次真实网络调用 ==")

	rep, err := cli.Ping(ctx, &flowv1.PingRequest{Seq: 7})
	fmt.Printf("Unary      Ping(7) → %v, err=%v\n", rep.GetPong(), err)

	ds, err := cli.Download(ctx, &flowv1.DownloadRequest{Count: 5, Size: 8})
	if err != nil {
		panic(err)
	}
	var seqs []int32
	for {
		c, err := ds.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		seqs = append(seqs, c.GetSeq())
	}
	fmt.Printf("Server流   Download(5 条) → seq=%v，最后一次 Recv 返回 io.EOF\n", seqs)

	us, err := cli.Upload(ctx)
	if err != nil {
		panic(err)
	}
	for i := 0; i < 5; i++ {
		if err := us.Send(&flowv1.Chunk{Seq: int32(i), Payload: []byte("abcde")}); err != nil {
			panic(err)
		}
	}
	if err := us.CloseSend(); err != nil { // 半关闭：客户端说完，仍继续听
		panic(err)
	}
	var up flowv1.UploadReply
	err = us.RecvMsg(&up) // CloseSend 后服务端才收齐，才会回包
	fmt.Printf("Client流   Upload(5 条) → 半关闭后服务端回 count=%d bytes=%d, err=%v\n",
		up.GetCount(), up.GetBytes(), err)

	cs, err := cli.Chat(ctx)
	if err != nil {
		panic(err)
	}
	var echoes []string
	for i, s := range []string{"a", "b", "c", "d", "e"} {
		if err := cs.Send(&flowv1.ChatMessage{Text: s}); err != nil {
			panic(err)
		}
		msg, err := cs.Recv()
		if err != nil {
			panic(err)
		}
		echoes = append(echoes, msg.GetText())
		_ = i
	}
	if err := cs.CloseSend(); err != nil {
		panic(err)
	}
	_, err = cs.Recv()
	fmt.Printf("双向流     Chat(5 条) → %v，CloseSend 后 Recv 返回 %v\n", echoes, err)
	fmt.Println()
}

// ② 流控：在途字节峰值用同一口径（服务端 Send 完成 - 客户端 Recv 完成）实测。
func flowControl(addr string) {
	const (
		count    = 160
		size     = 64 * 1024
		slowWait = 2 * time.Millisecond
	)
	fmt.Println("== ② 流控：160 × 64 KiB，客户端每条停 2 ms，两组初始窗口 ==")
	for _, win := range []int32{64 * 1024, 4 * 1024 * 1024} {
		downloadSentBytes.Store(0)
		downloadRecvBytes.Store(0)
		downloadFirstSend.Store(0)
		downloadLastSend.Store(0)

		conn := dial(addr,
			grpc.WithInitialWindowSize(win),
			grpc.WithInitialConnWindowSize(win),
		)
		cli := flowv1.NewFlowServiceClient(conn)
		stream, err := cli.Download(ctxWithToken(), &flowv1.DownloadRequest{Count: count, Size: size})
		if err != nil {
			panic(err)
		}
		start := time.Now()
		peak := int64(0)
		recvCount := 0
		for {
			chunk, err := stream.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				panic(err)
			}
			downloadRecvBytes.Add(chunkWireSize(chunk))
			recvCount++
			if inflight := downloadSentBytes.Load() - downloadRecvBytes.Load(); inflight > peak {
				peak = inflight
			}
			time.Sleep(slowWait)
		}
		clientElapsed := time.Since(start)
		serverElapsed := time.Duration(downloadLastSend.Load() - downloadFirstSend.Load())
		conn.Close()

		winLabel := "64 KiB"
		if win > 1024*1024 {
			winLabel = "4 MiB"
		}
		fmt.Printf("窗口 %-5s：收到 %d 条，服务端发完 %.0f ms，客户端收完 %.0f ms，在途峰值 %.1f KiB\n",
			winLabel, recvCount,
			float64(serverElapsed.Microseconds())/1000,
			float64(clientElapsed.Microseconds())/1000,
			float64(peak)/1024)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("（本机 Go %s，进程 HeapAlloc=%.1f MiB；在途字节是同一条流上 Send 完成减 Recv 完成的差）\n\n", runtime.Version(), float64(m.HeapAlloc)/(1<<20))
}

// ③ 真实失败路径。
func failures(addr string) {
	conn := dial(addr)
	defer conn.Close()
	cli := flowv1.NewFlowServiceClient(conn)
	ctx := ctxWithToken()

	fmt.Println("== ③ 失败路径：业务上限、协议上限、半关闭 ==")

	us, _ := cli.Upload(ctx)
	for i := 0; i < maxChunksPerStream+1; i++ {
		_ = us.Send(&flowv1.Chunk{Payload: []byte("x")})
	}
	_, err := us.CloseAndRecv()
	fmt.Printf("单流上限   Upload 发 %d 条（限制 %d）→ %v\n", maxChunksPerStream+1, maxChunksPerStream, err)

	_, err = cli.Burst(ctx, &flowv1.BurstRequest{Payload: make([]byte, 5<<20)})
	fmt.Printf("协议上限   Burst 发 5 MiB → %v\n", err)

	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	us2, _ := cli.Upload(short)
	var zero flowv1.UploadReply
	err = us2.RecvMsg(&zero) // 既不 Send 也不 CloseSend，服务端会一直等，直到 ctx 到期
	fmt.Printf("半关闭     Upload 不开口也不关闭，100ms → %v\n\n", err)
}

// ④ 拦截器顺序：好顺序 / 错顺序，同一请求对照。
func interceptorOrder(goodAddr, badAddr string, good, bad *interceptorSet) {
	fmt.Println("== ④ 拦截器顺序：真实 grpc.ChainUnaryInterceptor / ChainStreamInterceptor ==")
	fmt.Printf("服务端 A 注册顺序：auth → limit → metrics → count → handler（%s）\n", good.label)
	fmt.Println("  带 x-token 调用 Ping(7)：")
	connA := dial(goodAddr)
	rep, err := flowv1.NewFlowServiceClient(connA).Ping(ctxWithToken(), &flowv1.PingRequest{Seq: 7})
	fmt.Printf("  client: %v, err=%v\n", rep.GetPong(), err)
	connA.Close()

	fmt.Println("  不带 x-token 调用 Ping(8)：")
	h0, m0 := good.handlerCalls.Load(), good.metricsCalls.Load()
	connA = dial(goodAddr)
	_, err = flowv1.NewFlowServiceClient(connA).Ping(context.Background(), &flowv1.PingRequest{Seq: 8})
	fmt.Printf("  client err=%v；本次 handler +%d，metrics +%d\n",
		err, good.handlerCalls.Load()-h0, good.metricsCalls.Load()-m0)
	connA.Close()

	fmt.Printf("服务端 B 注册顺序：metrics → auth → limit → count → handler（%s）\n", bad.label)
	fmt.Println("  不带 x-token 调用 Ping(8)：")
	h0, m0 = bad.handlerCalls.Load(), bad.metricsCalls.Load()
	connB := dial(badAddr)
	_, err = flowv1.NewFlowServiceClient(connB).Ping(context.Background(), &flowv1.PingRequest{Seq: 8})
	fmt.Printf("  client err=%v；本次 handler +%d，metrics +%d（多算一次没到业务的调用）\n",
		err, bad.handlerCalls.Load()-h0, bad.metricsCalls.Load()-m0)
	connB.Close()

	fmt.Println("  服务端 A 的 Chat(stream)，带 x-token：")
	connA = dial(goodAddr)
	cs, _ := flowv1.NewFlowServiceClient(connA).Chat(ctxWithToken())
	for _, s := range []string{"a", "b", "c"} {
		_ = cs.Send(&flowv1.ChatMessage{Text: s})
		_, _ = cs.Recv()
	}
	_ = cs.CloseSend()
	connA.Close()
	fmt.Println()
}

func main() {
	serve := flag.String("serve", "", "只启动服务端，例如 127.0.0.1:50052，供 grpcurl 调用")
	flag.Parse()

	good := &interceptorSet{label: "顺序正确"}
	bad := &interceptorSet{label: "顺序错误"}

	if *serve != "" {
		startServer(*serve,
			grpc.ChainUnaryInterceptor(good.authUnary, good.limitUnary, good.metricsUnary, good.countUnary),
			grpc.ChainStreamInterceptor(good.authStream, good.limitStream, good.metricsStream, good.countStream),
		)
		fmt.Println("gRPC 服务端已启动：" + *serve)
		select {}
	}

	lisA, srvA := startServer("127.0.0.1:0",
		grpc.ChainUnaryInterceptor(good.authUnary, good.limitUnary, good.metricsUnary, good.countUnary),
		grpc.ChainStreamInterceptor(good.authStream, good.limitStream, good.metricsStream, good.countStream),
	)
	defer srvA.GracefulStop()
	lisB, srvB := startServer("127.0.0.1:0",
		grpc.ChainUnaryInterceptor(bad.metricsUnary, bad.authUnary, bad.limitUnary, bad.countUnary),
		grpc.ChainStreamInterceptor(bad.metricsStream, bad.authStream, bad.limitStream, bad.countStream),
	)
	defer srvB.GracefulStop()

	fourModes(lisA.Addr().String())
	flowControl(lisA.Addr().String())
	failures(lisA.Addr().String())
	interceptorOrder(lisA.Addr().String(), lisB.Addr().String(), good, bad)
}
