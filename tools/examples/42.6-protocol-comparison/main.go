// 生产版：同一套业务（CreateOrder），四种协议各起一个真实服务，
// 用真实客户端在同一台机器上跑同一批请求，数线上真实字节、量真实延迟分位。
//
//	go run .            # 完整实验矩阵：回环 / 注入 20ms RTT / 两条失败路径
//	go run . -serve     # 只起服务，固定端口 18081-18084，供 curl 与 grpcurl 手工验
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/apache/thrift/lib/go/thrift"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"

	orderv1 "demo/gen"
	order "demo/thriftgen/order"
)

// ---------------------------------------------------------------- 业务

type payload struct {
	Sku     string `json:"sku"`
	Qty     int32  `json:"qty"`
	TraceID string `json:"trace_id"`
}

type reply struct {
	OrderID    string `json:"order_id"`
	TotalCents int32  `json:"total_cents"`
}

var (
	serialMode int32 // 1 = 服务端串行处理，用来量「多路复用遇到串行下游」
	serialMu   sync.Mutex
)

func handle(w http.ResponseWriter, r *http.Request) {
	if atomic.LoadInt32(&serialMode) == 1 {
		serialMu.Lock()
		defer serialMu.Unlock()
		time.Sleep(time.Millisecond)
	}
	var p payload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("content-type", "application/json")
	_ = json.NewEncoder(w).Encode(reply{OrderID: "o-" + p.Sku, TotalCents: p.Qty * 999})
}

type grpcSrv struct{ orderv1.UnimplementedOrderServiceServer }

func (grpcSrv) CreateOrder(_ context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderReply, error) {
	return &orderv1.CreateOrderReply{OrderId: "o-" + req.Sku, TotalCents: req.Qty * 999}, nil
}

func (grpcSrv) CreateOrders(stream grpc.ClientStreamingServer[orderv1.CreateOrderRequest, orderv1.CreateOrderReply]) error {
	var n, cents int32
	for {
		req, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&orderv1.CreateOrderReply{OrderId: fmt.Sprintf("o-batch-%d", n), TotalCents: cents})
		}
		if err != nil {
			return err
		}
		n++
		cents += req.Qty * 999
	}
}

type thriftSrv struct{}

func (thriftSrv) CreateOrder(_ context.Context, req *order.CreateOrderRequest) (*order.CreateOrderReply, error) {
	return &order.CreateOrderReply{OrderId: "o-" + req.Sku, TotalCents: req.Qty * 999}, nil
}

// ---------------------------------------------------------------- 起服务

type servers struct{ h1, h2, grpc, thrift string }

func startServers(ports [4]string) *servers {
	s := &servers{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/orders", handle)

	l1, err := net.Listen("tcp", ports[0])
	must(err)
	s.h1 = l1.Addr().String()
	go func() { _ = http.Serve(l1, mux) }()

	// h2c：明文跑 HTTP/2，省掉证书，两种协议才好对照
	l2, err := net.Listen("tcp", ports[1])
	must(err)
	s.h2 = l2.Addr().String()
	go func() { _ = (&http.Server{Handler: h2c.NewHandler(mux, &http2.Server{})}).Serve(l2) }()

	l3, err := net.Listen("tcp", ports[2])
	must(err)
	s.grpc = l3.Addr().String()
	gs := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(gs, grpcSrv{})
	reflection.Register(gs) // 让 grpcurl 不用 .proto 也能列方法、发请求
	go func() { _ = gs.Serve(l3) }()

	s.thrift = ports[3]
	if s.thrift == "127.0.0.1:0" {
		s.thrift = freePort() // Thrift 的 server socket 直接 Listen，端口要提前定
	}
	conf := &thrift.TConfiguration{}
	tsock, err := thrift.NewTServerSocket(s.thrift)
	must(err)
	pf := thrift.NewTBinaryProtocolFactoryConf(conf)
	tsrv := thrift.NewTSimpleServer4(order.NewOrderServiceProcessor(thriftSrv{}),
		tsock, thrift.NewTFramedTransportFactoryConf(thrift.NewTTransportFactory(), conf), pf)
	go func() { _ = tsrv.Serve() }()

	return s
}

// ---------------------------------------------------------------- 延迟注入代理

// delayProxy 给一条 TCP 连接加单程延迟 d：每个「包」在链路上飞 d 才到对端，多个包可以前后脚在路上（不排队等）。
// 单程 d、一个来回就是 2d，和真实网络的 RTT 同构；它是近似——真实网络还会丢包、乱序、抖动。
func delayProxy(target string, d time.Duration) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				up, err := net.Dial("tcp", target)
				if err != nil {
					c.Close()
					return
				}
				var wg sync.WaitGroup
				wg.Add(2)
				go pipeDelayed(up, c, d, &wg)
				go pipeDelayed(c, up, d, &wg)
				wg.Wait()
				_ = c.Close()
				_ = up.Close()
			}(c)
		}
	}()
	return l.Addr().String(), nil
}

// pipeDelayed 只加「飞行时间」，不改变包的先后节奏：每个包在读到的时刻 + d 被发出去，
// 所以连发的多个包会前后脚到达（而不是一个包等 d、下一个再等 d）。
// 真实网络还会丢包、乱序、抖动；这段代理只复现「往返要多久」这一件事。
func pipeDelayed(dst, src net.Conn, d time.Duration, wg *sync.WaitGroup) {
	defer wg.Done()
	type chunk struct {
		b  []byte
		at time.Time
	}
	ch := make(chan chunk, 1024)
	go func() {
		defer close(ch)
		for {
			buf := make([]byte, 16<<10)
			n, err := src.Read(buf)
			if n > 0 {
				ch <- chunk{b: buf[:n], at: time.Now()}
			}
			if err != nil {
				return
			}
		}
	}()
	for c := range ch {
		time.Sleep(time.Until(c.at.Add(d)))
		if _, err := dst.Write(c.b); err != nil {
			return
		}
	}
}

func proxies(target string, n int, d time.Duration) []string {
	out := make([]string, n)
	for i := range out {
		a, err := delayProxy(target, d)
		must(err)
		out[i] = a
	}
	return out
}

// ---------------------------------------------------------------- 字节计数

type counter struct{ r, w int64 }

func (c *counter) addR(n int) { atomic.AddInt64(&c.r, int64(n)) }
func (c *counter) addW(n int) { atomic.AddInt64(&c.w, int64(n)) }
func (c *counter) total() int64 {
	return atomic.LoadInt64(&c.r) + atomic.LoadInt64(&c.w)
}
func (c *counter) reset()         { atomic.StoreInt64(&c.r, 0); atomic.StoreInt64(&c.w, 0) }
func (c *counter) perReq(n int) float64 {
	return float64(c.total()) / float64(n)
}

type countConn struct {
	net.Conn
	c *counter
}

func (c *countConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.c.addR(n)
	return n, err
}

func (c *countConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.c.addW(n)
	return n, err
}

// roundRobin 在若干后端地址里轮着拨：一个 URL 主机、多条真实连接，
// 这样 MaxConnsPerHost 才等于真实连接数，keep-alive 也才留得住。
func roundRobin(addrs []string) func(ctx context.Context) (net.Conn, error) {
	var i int64
	return func(ctx context.Context) (net.Conn, error) {
		a := addrs[int(atomic.AddInt64(&i, 1)-1)%len(addrs)]
		var d net.Dialer
		return d.DialContext(ctx, "tcp", a)
	}
}

// ---------------------------------------------------------------- 客户端

const vhost = "order.local" // 只用来做 URL 主机名，真实连接由拨号函数决定

func newHTTP1(dials func(context.Context) (net.Conn, error), conns int, keepAlive bool, c *counter) *http.Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := dials(ctx)
			if err != nil {
				return nil, err
			}
			return &countConn{Conn: conn, c: c}, nil
		},
		MaxConnsPerHost:     conns,
		MaxIdleConnsPerHost: conns,
		DisableKeepAlives:   !keepAlive,
	}
	return &http.Client{Transport: tr}
}

func newHTTP2(dials func(context.Context) (net.Conn, error), c *counter) *http.Client {
	tr := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, _, _ string, _ *tls.Config) (net.Conn, error) {
			conn, err := dials(ctx)
			if err != nil {
				return nil, err
			}
			return &countConn{Conn: conn, c: c}, nil
		},
	}
	return &http.Client{Transport: tr}
}

func postJSON(ctx context.Context, cl *http.Client, p payload) error {
	b, _ := json.Marshal(p)
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+vhost+"/v1/orders", bytes.NewReader(b))
	req.Header.Set("content-type", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func newGRPC(dials func(context.Context) (net.Conn, error), c *counter) *grpc.ClientConn {
	conn, err := grpc.NewClient("passthrough:///"+vhost,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			raw, err := dials(ctx)
			if err != nil {
				return nil, err
			}
			return &countConn{Conn: raw, c: c}, nil
		}),
	)
	must(err)
	return conn
}

func newThriftPool(addrs []string, c *counter) chan *order.OrderServiceClient {
	conf := &thrift.TConfiguration{}
	pf := thrift.NewTBinaryProtocolFactoryConf(conf)
	ch := make(chan *order.OrderServiceClient, len(addrs))
	for _, a := range addrs {
		var d net.Dialer
		raw, err := dialWithRetry(&d, a)
		must(err)
		// 计数连接套在 Thrift 的 socket 外面，量的就是线上真实字节
		sock := thrift.NewTSocketFromConnConf(&countConn{Conn: raw, c: c}, conf)
		tr := thrift.NewTFramedTransportConf(sock, conf)
		ch <- order.NewOrderServiceClientFactory(tr, pf)
	}
	return ch
}

// dialWithRetry：Thrift 的服务端在 Serve 里才 Listen，这里等它一下（最多 2 秒）。
func dialWithRetry(d *net.Dialer, addr string) (net.Conn, error) {
	var err error
	for i := 0; i < 100; i++ {
		var c net.Conn
		if c, err = d.Dial("tcp", addr); err == nil {
			return c, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil, err
}

// freePort 借一个当前空闲的端口给 Thrift 用（它的 server socket API 不接受 net.Listener）。
func freePort() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	a := l.Addr().String()
	_ = l.Close()
	return a
}

// ---------------------------------------------------------------- 跑批

type result struct {
	name     string
	total    time.Duration
	p50, p99 time.Duration
	bytes    float64
	ok, fail int
}

func runBatch(name string, n, conc int, warm int, fn func(i int) error) result {
	for i := 0; i < warm; i++ {
		_ = fn(i)
	}
	lat := make([]time.Duration, 0, n)
	var fail int64
	jobs := make(chan int, n)
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)

	start := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				t0 := time.Now()
				err := fn(i)
				d := time.Since(t0)
				if err != nil {
					atomic.AddInt64(&fail, 1)
					continue
				}
				mu.Lock()
				lat = append(lat, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	total := time.Since(start)

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	pick := func(q float64) time.Duration {
		if len(lat) == 0 {
			return 0
		}
		return lat[int(float64(len(lat)-1)*q)]
	}
	return result{name: name, total: total, p50: pick(0.50), p99: pick(0.99), ok: len(lat), fail: int(fail)}
}

// ---------------------------------------------------------------- 实验

func main() {
	serveOnly := flag.Bool("serve", false, "只起服务，固定端口 18081-18084")
	n := flag.Int("n", 1000, "每轮请求数")
	rtt := flag.Duration("rtt", 20*time.Millisecond, "注入的单程延迟（一个来回约 2×）")
	call := flag.String("call", "", "单次调用演示：http / http1 / grpc / thrift（配合 -addr）")
	addr := flag.String("addr", "", "单次调用的地址，例如 127.0.0.1:18083")
	flag.Parse()

	if *call != "" {
		oneShot(*call, *addr)
		return
	}

	var ports [4]string
	if *serveOnly {
		ports = [4]string{"127.0.0.1:18081", "127.0.0.1:18082", "127.0.0.1:18083", "127.0.0.1:18084"}
	} else {
		for i := range ports {
			ports[i] = "127.0.0.1:0"
		}
	}
	s := startServers(ports)
	if *serveOnly {
		fmt.Printf("HTTP/1.1  %s  POST /v1/orders\n", s.h1)
		fmt.Printf("HTTP/2    %s  POST /v1/orders  (h2c)\n", s.h2)
		fmt.Printf("gRPC      %s  order.v1.OrderService/CreateOrder\n", s.grpc)
		fmt.Printf("Thrift    %s  order.OrderService:CreateOrder\n", s.thrift)
		fmt.Println("Ctrl-C 结束")
		select {}
	}

	half := *rtt / 2
	px1 := proxies(s.h1, 6, half)   // HTTP/1.1：6 条连接就是并发上限
	px2 := proxies(s.h2, 1, half)   // HTTP/2：1 条连接够用
	px3 := proxies(s.grpc, 1, half) // gRPC：1 条连接够用
	pxT := proxies(s.thrift, 6, half)

	ctx := context.Background()
	req := payload{Sku: "sku-9", Qty: 2, TraceID: "7f3a2c1e-9b4d-4c8a"}
	gre := &orderv1.CreateOrderRequest{Sku: "sku-9", Qty: 2, TraceId: "7f3a2c1e-9b4d-4c8a"}
	threq := &order.CreateOrderRequest{Sku: "sku-9", Qty: 2, TraceId: "7f3a2c1e-9b4d-4c8a"}

	var rows []result

	// 第一组：回环，不注入延迟
	{
		var c1, c2, c3, c4 counter
		h1 := newHTTP1(roundRobin([]string{s.h1}), 6, true, &c1)
		h2 := newHTTP2(roundRobin([]string{s.h2}), &c2)
		gc := newGRPC(roundRobin([]string{s.grpc}), &c3)
		g := orderv1.NewOrderServiceClient(gc)
		tp := newThriftPool([]string{s.thrift}, &c4)

		sc := []struct {
			name string
			c    *counter
			fn   func(i int) error
		}{
			{"回环 HTTP/1.1 + JSON（6 连接）", &c1, func(i int) error { return postJSON(ctx, h1, req) }},
			{"回环 HTTP/2 + JSON（1 连接 / 100 路）", &c2, func(i int) error { return postJSON(ctx, h2, req) }},
			{"回环 gRPC 一元（1 连接 / 100 路）", &c3, func(i int) error {
				_, err := g.CreateOrder(ctx, gre)
				return err
			}},
			{"回环 Thrift（TBinary + TFramed，6 连接）", &c4, func(i int) error {
				c := <-tp
				_, err := c.CreateOrder(ctx, threq)
				tp <- c
				return err
			}},
		}
		for _, x := range sc {
			x.c.reset()
			r := runBatch(x.name, *n, 100, 20, x.fn)
			r.bytes = x.c.perReq(*n)
			rows = append(rows, r)
		}
	}

	// 第二组：注入 RTT（单程 half，往返约 20ms）
	{
		var c1, c2, c3, c4 counter
		h1 := newHTTP1(roundRobin(px1), 6, true, &c1)
		h2 := newHTTP2(roundRobin(px2), &c2)
		gc := newGRPC(roundRobin(px3), &c3)
		g := orderv1.NewOrderServiceClient(gc)
		tp := newThriftPool(pxT, &c4)

		sc := []struct {
			name string
			c    *counter
			fn   func(i int) error
		}{
			{fmt.Sprintf("RTT %v HTTP/1.1 + JSON（6 连接）", *rtt), &c1, func(i int) error { return postJSON(ctx, h1, req) }},
			{fmt.Sprintf("RTT %v HTTP/2 + JSON（1 连接 / 100 路）", *rtt), &c2, func(i int) error { return postJSON(ctx, h2, req) }},
			{fmt.Sprintf("RTT %v gRPC 一元（1 连接 / 100 路）", *rtt), &c3, func(i int) error {
				_, err := g.CreateOrder(ctx, gre)
				return err
			}},
			{fmt.Sprintf("RTT %v Thrift（6 连接）", *rtt), &c4, func(i int) error {
				c := <-tp
				_, err := c.CreateOrder(ctx, threq)
				tp <- c
				return err
			}},
		}
		for _, x := range sc {
			x.c.reset()
			r := runBatch(x.name, *n, 100, 20, x.fn)
			r.bytes = x.c.perReq(*n)
			rows = append(rows, r)
		}
	}

	// 第三组：gRPC 客户端流，1 条流发完 n 条
	{
		var c5 counter
		gc := newGRPC(roundRobin(px3), &c5)
		g := orderv1.NewOrderServiceClient(gc)
		c5.reset()
		r := runBatch(fmt.Sprintf("RTT %v gRPC 客户端流（1 条流发 %d 条）", *rtt, *n), 1, 1, 0, func(int) error {
			st, err := g.CreateOrders(ctx)
			if err != nil {
				return err
			}
			for i := 0; i < *n; i++ {
				if err := st.Send(gre); err != nil {
					return err
				}
			}
			_, err = st.CloseAndRecv()
			return err
		})
		r.bytes = c5.perReq(*n)
		rows = append(rows, r)
	}

	// 第四组：并发上限怎么影响总耗时（HTTP/2 单连接，固定 300 条、固定 RTT）
	tableRows := make([]result, 0, 4)
	for _, conc := range []int{6, 20, 50, 100} {
		var cc counter
		h2 := newHTTP2(roundRobin(px2), &cc)
		cc.reset()
		r := runBatch(fmt.Sprintf("%d 路", conc), 300, conc, 10, func(i int) error {
			return postJSON(ctx, h2, req)
		})
		r.bytes = cc.perReq(300)
		tableRows = append(tableRows, r)
	}
	fmt.Printf("\n=== 并发上限 vs 总耗时（HTTP/2 单连接，300 条请求，RTT 20ms）===\n")
	fmt.Printf("%-8s %10s %10s %10s\n", "并发", "总耗时", "P50", "P99")
	for _, r := range tableRows {
		fmt.Printf("%-8s %10v %10v %10v\n", r.name, r.total.Round(time.Millisecond), r.p50.Round(time.Millisecond), r.p99.Round(time.Millisecond))
	}

	// 失败路径 ①：把 gRPC 客户端指到一个只讲 HTTP/1.1 的端口——协议栈对不上，调用直接失败
	{
		var c6 counter
		gc := newGRPC(roundRobin([]string{s.h1}), &c6)
		g := orderv1.NewOrderServiceClient(gc)
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := g.CreateOrder(cctx, gre)
		cancel()
		fmt.Printf("\n失败路径①：gRPC 客户端指向 HTTP/1.1 端口（只讲 h1 的网关/老服务）\n  err = %v\n", err)
	}

	// 失败路径 ②：HTTP/2 一条连接塞 100 路，服务端却只能串行处理
	{
		atomic.StoreInt32(&serialMode, 1)
		var c8 counter
		h2 := newHTTP2(roundRobin([]string{s.h2}), &c8)
		c8.reset()
		r := runBatch("回环 HTTP/2（100 路并发，服务端串行 1ms/请求）", 300, 100, 0, func(i int) error {
			return postJSON(ctx, h2, req)
		})
		r.bytes = c8.perReq(300)
		rows = append(rows, r)
		atomic.StoreInt32(&serialMode, 0)
	}

	printRows(rows)
}

func printRows(rows []result) {
	fmt.Printf("%-52s %9s %9s %9s %9s %4s\n", "场景", "总耗时", "P50", "P99", "字节/请求", "失败")
	for _, r := range rows {
		fmt.Printf("%-52s %9v %9v %9v %9.0f %4d\n",
			r.name, r.total.Round(time.Millisecond), r.p50.Round(time.Microsecond), r.p99.Round(time.Microsecond), r.bytes, r.fail)
	}
}

// oneShot：同一笔业务，三条路各调一次——这正是「双栈 + 可回滚」在代码里的样子：
// 换协议只换客户端，业务实现一份。
func oneShot(kind, addr string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	switch kind {
	case "grpc":
		cc, err := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		must(err)
		defer cc.Close()
		r, err := orderv1.NewOrderServiceClient(cc).CreateOrder(ctx, &orderv1.CreateOrderRequest{Sku: "sku-9", Qty: 2, TraceId: "7f3a"})
		fmt.Printf("gRPC    -> orderId=%s totalCents=%d err=%v\n", r.GetOrderId(), r.GetTotalCents(), err)
	case "thrift":
		var d net.Dialer
		raw, err := d.Dial("tcp", addr)
		must(err)
		conf := &thrift.TConfiguration{}
		sock := thrift.NewTSocketFromConnConf(raw, conf)
		tr := thrift.NewTFramedTransportConf(sock, conf)
		cl := order.NewOrderServiceClientFactory(tr, thrift.NewTBinaryProtocolFactoryConf(conf))
		r, err := cl.CreateOrder(ctx, &order.CreateOrderRequest{Sku: "sku-9", Qty: 2, TraceId: "7f3a"})
		fmt.Printf("Thrift  -> orderId=%s totalCents=%d err=%v\n", r.GetOrderId(), r.GetTotalCents(), err)
	default: // http / http1
		c := &counter{}
		cl := newHTTP1(roundRobin([]string{addr}), 1, true, c)
		b, _ := json.Marshal(payload{Sku: "sku-9", Qty: 2, TraceID: "7f3a"})
		req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+vhost+"/v1/orders", bytes.NewReader(b))
		req.Header.Set("content-type", "application/json")
		resp, err := cl.Do(req)
		if err != nil {
			fmt.Printf("HTTP/1.1 -> err=%v\n", err)
			return
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		fmt.Printf("HTTP/1.1 -> %d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "启动失败：", err)
		os.Exit(1)
	}
}
