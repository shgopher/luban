// Package client 把「注册中心视图 → gRPC resolver → P2C picker」串起来。
package client

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"luban424/balancer"
	pb "luban424/proto"
	"luban424/registry"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	reg         registry.Registry
	cc          *grpc.ClientConn
	holder      *balancer.Holder
	mu          sync.Mutex
	current     []registry.Backend
	stale       bool
	updateCount int
	cancel      context.CancelFunc
}

func New(reg registry.Registry, policy string) (*Client, error) {
	balancer.Register()
	builder, holder := balancer.NewResolver()
	config := fmt.Sprintf(`{"loadBalancingConfig":[{"%s":{}}]}`, balancer.Name)
	if policy == "round_robin" {
		config = `{"loadBalancingConfig":[{"round_robin":{}}]}`
	}
	cc, err := grpc.NewClient("luban424:///orders-service",
		grpc.WithResolvers(builder),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(config),
	)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{reg: reg, cc: cc, holder: holder, cancel: cancel}
	c.refresh(ctx)
	go c.runUpdates(ctx)
	return c, nil
}

func (c *Client) refresh(ctx context.Context) {
	listCtx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	bs, err := c.reg.List(listCtx)
	if err != nil {
		c.mu.Lock()
		c.stale = true
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	changed := len(bs) != len(c.current)
	if !changed {
		for i := range bs {
			if bs[i].Addr != c.current[i].Addr {
				changed = true
				break
			}
		}
	}
	c.current = bs
	c.stale = false
	if changed {
		c.updateCount++
		addrs := make([]string, 0, len(bs))
		for _, b := range bs {
			addrs = append(addrs, b.Addr)
		}
		c.holder.Update(addrs)
	}
	c.mu.Unlock()
}

func (c *Client) runUpdates(ctx context.Context) {
	watch := c.reg.Watch(ctx)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case v, ok := <-watch:
			if !ok {
				return
			}
			if v.Err == nil {
				c.mu.Lock()
				c.current = v.Backends
				c.stale = false
				c.updateCount++
				addrs := make([]string, 0, len(v.Backends))
				for _, b := range v.Backends {
					addrs = append(addrs, b.Addr)
				}
				c.holder.Update(addrs)
				c.mu.Unlock()
			}
		case <-tick.C:
			c.refresh(ctx)
		}
	}
}

func (c *Client) View() ([]registry.Backend, bool, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]registry.Backend(nil), c.current...)
	return out, c.stale, c.updateCount
}

type LoadResult struct {
	Counts  map[string]int
	P50     time.Duration
	P99     time.Duration
	OK      int
	Failed  int
	LastErr string
}

func (c *Client) Load(ctx context.Context, n int) LoadResult {
	cli := pb.NewOrdersClient(c.cc)
	r := LoadResult{Counts: map[string]int{}}
	lats := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		start := time.Now()
		resp, err := cli.Get(ctx, &pb.GetRequest{User: fmt.Sprintf("u%d", i)})
		lats = append(lats, time.Since(start))
		if err != nil {
			r.Failed++
			r.LastErr = err.Error()
			continue
		}
		r.OK++
		r.Counts[resp.GetBackend()]++
	}
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	if len(lats) > 0 {
		r.P50 = lats[len(lats)/2]
		r.P99 = lats[len(lats)*99/100]
	}
	return r
}

// Stream 用一条长流连续发 n 条（one=true，只选一次），或每条各开一条流。
func (c *Client) Stream(ctx context.Context, one bool, n int) map[string]int {
	cli := pb.NewOrdersClient(c.cc)
	counts := map[string]int{}
	consume := func(stream pb.Orders_ChatClient) {
		for i := 0; i < n; i++ {
			_ = stream.Send(&pb.GetRequest{User: fmt.Sprintf("m%d", i)})
			resp, err := stream.Recv()
			if err == nil {
				counts[resp.GetBackend()]++
			}
		}
		_ = stream.CloseSend()
	}
	if one {
		stream, err := cli.Chat(ctx)
		if err == nil {
			consume(stream)
		}
		return counts
	}
	for i := 0; i < n; i++ {
		stream, err := cli.Chat(ctx)
		if err != nil {
			continue
		}
		consumeOne := func() {
			_ = stream.Send(&pb.GetRequest{User: fmt.Sprintf("m%d", i)})
			resp, err := stream.Recv()
			if err == nil {
				counts[resp.GetBackend()]++
			}
		}
		consumeOne()
		_ = stream.CloseSend()
	}
	return counts
}

func (c *Client) Close() error {
	c.cancel()
	return c.cc.Close()
}
