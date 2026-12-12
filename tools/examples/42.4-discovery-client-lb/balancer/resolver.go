package balancer

import (
	"sync"

	"google.golang.org/grpc/resolver"
)

// manual 是一个 gRPC resolver：服务发现程序拿到地址后调用 holder.Update，
// gRPC 才会重建子连接。scheme 固定为 luban424:///orders-service。
type manualBuilder struct{ holder *Holder }

func (b *manualBuilder) Scheme() string { return "luban424" }

func (b *manualBuilder) Build(_ resolver.Target, cc resolver.ClientConn, _ resolver.BuildOptions) (resolver.Resolver, error) {
	m := &manual{cc: cc}
	b.holder.mu.Lock()
	b.holder.m = m
	addrs := append([]string(nil), b.holder.addrs...)
	b.holder.mu.Unlock()
	if len(addrs) > 0 {
		m.Update(addrs) // 发现可能早于第一次 RPC，这里补推一次
	}
	return m, nil
}

type Holder struct {
	mu    sync.Mutex
	m     *manual
	addrs []string
}

func (h *Holder) Update(addrs []string) {
	h.mu.Lock()
	h.addrs = append([]string(nil), addrs...)
	m := h.m
	h.mu.Unlock()
	if m != nil {
		m.Update(addrs)
	}
}

type manual struct {
	mu sync.Mutex
	cc resolver.ClientConn
}

func (m *manual) Update(addrs []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]resolver.Address, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, resolver.Address{Addr: a})
	}
	m.cc.UpdateState(resolver.State{Addresses: out})
}

func (m *manual) ResolveNow(resolver.ResolveNowOptions) {}
func (m *manual) Close()                                {}

// NewResolver 返回要给 grpc.NewClient 的 builder，以及发现程序用来推地址的 holder。
func NewResolver() (*manualBuilder, *Holder) {
	h := &Holder{}
	return &manualBuilder{holder: h}, h
}
