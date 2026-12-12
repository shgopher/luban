// Package balancer 是一个可独立跑的 gRPC P2C + EWMA 反馈选择器。
// 五个常数沿用 go-zero v1.9.2 zrpc/internal/balancer/p2c 的默认值（源头标注为 Finagle）。
package balancer

import (
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/balancer"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/resolver"
)

const (
	Name            = "luban_p2c"
	decayTime       = 10 * time.Second // 相邻两次完成间隔超过它，历史权重降到 1/e
	forcePick       = 1 * time.Second  // 超过 1s 没被选中就强制探一次，防饿死
	initSuccess     = 1000             // 新节点的乐观成功率初值
	throttleSuccess = 500              // 成功率 EWMA 低于它视为不健康
	pickTimes       = 3                // 找「两个健康节点」最多试几次
)

type NodeStats struct {
	Picks    uint64
	Failures uint64
}

type counters struct {
	picks    atomic.Uint64
	failures atomic.Uint64
}

var global sync.Map // addr -> *counters；示例程序每个进程只建一个客户端

func counter(addr string) *counters {
	v, _ := global.LoadOrStore(addr, &counters{})
	return v.(*counters)
}

// Stats 返回每个地址被选中的次数与失败次数，供示例程序打印。
func Stats() map[string]NodeStats {
	out := map[string]NodeStats{}
	global.Range(func(k, v any) bool {
		c := v.(*counters)
		out[k.(string)] = NodeStats{Picks: c.picks.Load(), Failures: c.failures.Load()}
		return true
	})
	return out
}

type node struct {
	addr     string
	sc       balancer.SubConn
	lag      atomic.Uint64
	success  atomic.Uint64
	inflight atomic.Int64
	last     atomic.Int64
	pick     atomic.Int64
}

func (n *node) load() int64 {
	lag := int64(math.Sqrt(float64(n.lag.Load() + 1)))
	return lag * (n.inflight.Load() + 1)
}

func (n *node) healthy() bool { return n.success.Load() > throttleSuccess }

func (n *node) done(start int64) func(balancer.DoneInfo) {
	return func(info balancer.DoneInfo) {
		n.inflight.Add(-1)
		now := time.Now().UnixNano()
		last := n.last.Swap(now)
		td := now - last
		if td < 0 {
			td = 0
		}
		w := math.Exp(-float64(td) / float64(decayTime))
		lag := now - start
		if lag < 0 {
			lag = 0
		}
		old := n.lag.Load()
		if old == 0 {
			w = 0 // 第一次完成，直接用本次样本
		}
		n.lag.Store(uint64(float64(old)*w + float64(lag)*(1-w)))

		success := uint64(initSuccess)
		if info.Err != nil {
			success = 0
			counter(n.addr).failures.Add(1)
		}
		oldSuccess := n.success.Load()
		n.success.Store(uint64(float64(oldSuccess)*w + float64(success)*(1-w)))
	}
}

type Builder struct{}

func (b *Builder) Name() string { return Name }

func (b *Builder) Build(cc balancer.ClientConn, _ balancer.BuildOptions) balancer.Balancer {
	return &p2c{cc: cc, r: rand.New(rand.NewSource(time.Now().UnixNano())), nodes: map[balancer.SubConn]*node{}}
}

type p2c struct {
	mu    sync.Mutex
	cc    balancer.ClientConn
	r     *rand.Rand
	nodes map[balancer.SubConn]*node
	ready []*node
}

func (p *p2c) UpdateClientConnState(s balancer.ClientConnState) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	wanted := map[string]bool{}
	for _, a := range s.ResolverState.Addresses {
		wanted[a.Addr] = true
		if _, ok := p.findLocked(a.Addr); ok {
			continue
		}
		sc, err := p.cc.NewSubConn([]resolver.Address{a}, balancer.NewSubConnOptions{})
		if err != nil {
			return err
		}
		n := &node{addr: a.Addr, sc: sc}
		n.success.Store(initSuccess)
		p.nodes[sc] = n
		sc.Connect()
	}
	for sc, n := range p.nodes {
		if wanted[n.addr] {
			continue
		}
		delete(p.nodes, sc)
		p.removeReadyLocked(n)
		sc.Shutdown()
	}
	p.publish()
	return nil
}

// publish 把当前 picker 交给 gRPC；自定义 Balancer 必须显式调用 UpdateState。
func (p *p2c) publish() {
	state := connectivity.Connecting
	if len(p.ready) > 0 {
		state = connectivity.Ready
	}
	p.cc.UpdateState(balancer.State{ConnectivityState: state, Picker: p})
}

func (p *p2c) findLocked(addr string) (*node, bool) {
	for _, n := range p.nodes {
		if n.addr == addr {
			return n, true
		}
	}
	return nil, false
}

func (p *p2c) removeReadyLocked(target *node) {
	out := p.ready[:0]
	for _, n := range p.ready {
		if n != target {
			out = append(out, n)
		}
	}
	p.ready = out
}

func (p *p2c) UpdateSubConnState(sc balancer.SubConn, state balancer.SubConnState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, ok := p.nodes[sc]
	if !ok {
		return
	}
	if state.ConnectivityState == connectivity.Ready {
		for _, r := range p.ready {
			if r == n {
				return
			}
		}
		p.ready = append(p.ready, n)
	} else {
		p.removeReadyLocked(n)
	}
	p.publish()
}

func (p *p2c) ResolverError(error) {}

func (p *p2c) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for sc := range p.nodes {
		sc.Shutdown()
	}
	p.nodes = map[balancer.SubConn]*node{}
	p.ready = nil
}

func (p *p2c) Pick(_ balancer.PickInfo) (balancer.PickResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.ready) == 0 {
		return balancer.PickResult{}, balancer.ErrNoSubConnAvailable
	}
	if len(p.ready) == 1 {
		return p.pickOne(p.ready[0]), nil
	}
	var a, b *node
	for i := 0; i < pickTimes; i++ {
		x := p.r.Intn(len(p.ready))
		y := p.r.Intn(len(p.ready))
		if y == x {
			continue
		}
		a, b = p.ready[x], p.ready[y]
		if a.healthy() && b.healthy() {
			break
		}
	}
	if a == nil {
		a, b = p.ready[0], p.ready[len(p.ready)-1]
	}
	if a.load() > b.load() {
		a, b = b, a
	}
	now := time.Now().UnixNano()
	last := b.pick.Load()
	if now-last > int64(forcePick) && b.healthy() && b.pick.CompareAndSwap(last, now) {
		return p.pickOne(b), nil
	}
	return p.pickOne(a), nil
}

func (p *p2c) pickOne(n *node) balancer.PickResult {
	start := time.Now().UnixNano()
	n.pick.Store(start)
	n.inflight.Add(1)
	counter(n.addr).picks.Add(1)
	return balancer.PickResult{SubConn: n.sc, Done: n.done(start)}
}

// ResetStats 清掉上一阶段的计数，便于对照打印。
func ResetStats() { global = sync.Map{} }

// Register 必须在 grpc.NewClient 之前调用。
func Register() { balancer.Register(&Builder{}) }

var _ balancer.Balancer = (*p2c)(nil)
