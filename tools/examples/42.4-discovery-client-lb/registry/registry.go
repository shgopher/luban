// Package registry 提供两种真实注册中心的实现：etcd 租约 + watch，Consul HTTP + blocking query。
// 客户端只依赖 Registry 接口，因此替换注册中心不需要改负载均衡代码。
package registry

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

const ServiceName = "orders-service"

type Backend struct {
	Addr    string `json:"addr"`
	DelayMS int    `json:"delay_ms"`
	Zone    string `json:"zone"`
}

func (b Backend) String() string {
	return fmt.Sprintf("%s(delay=%dms,zone=%s)", b.Addr, b.DelayMS, b.Zone)
}

func Sort(bs []Backend) {
	sort.Slice(bs, func(i, j int) bool { return bs[i].Addr < bs[j].Addr })
}

// View 是一次发现结果：要么拿到视图，要么说明为什么没拿到。
type View struct {
	Backends []Backend
	Err      error
	Source   string
}

type Registry interface {
	Name() string
	// Register 返回反注册函数；正常退出时调用它，进程被 kill 时不会调用。
	Register(ctx context.Context, b Backend) (func() error, error)
	List(ctx context.Context) ([]Backend, error)
	Watch(ctx context.Context) <-chan View
	Close() error
}

func addrs(bs []Backend) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.Addr)
	}
	return out
}

// FormatAddrs 把视图压成一行，方便和原始输出逐字对上。
func FormatAddrs(bs []Backend) string {
	Sort(bs)
	return strings.Join(addrs(bs), ",")
}
