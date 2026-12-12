package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// LeaseTTL 故意取 8 秒：足够看清「进程死了、租约还在」的窗口。
const LeaseTTL = 8

const etcdPrefix = "/luban/42.4/orders/"

type Etcd struct {
	cli *clientv3.Client
}

func NewEtcd(endpoints []string) (*Etcd, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		DialTimeout: 2 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := cli.Get(ctx, "health"); err != nil {
		cli.Close()
		return nil, fmt.Errorf("etcd %s 不可达: %w", strings.Join(endpoints, ","), err)
	}
	return &Etcd{cli: cli}, nil
}

func (e *Etcd) Name() string { return "etcd v3.5.16 (lease + watch)" }

func (e *Etcd) Register(ctx context.Context, b Backend) (func() error, error) {
	lease, err := e.cli.Grant(ctx, LeaseTTL)
	if err != nil {
		return nil, err
	}
	value, _ := json.Marshal(b)
	key := etcdPrefix + b.Addr
	if _, err := e.cli.Put(ctx, key, string(value), clientv3.WithLease(lease.ID)); err != nil {
		return nil, err
	}
	ka, err := e.cli.KeepAlive(context.Background(), lease.ID)
	if err != nil {
		return nil, err
	}
	go func() {
		for range ka { // 把响应排空，否则保持租约的心跳会停
		}
	}()
	unregister := func() error {
		_, err := e.cli.Revoke(context.Background(), lease.ID)
		return err
	}
	return unregister, nil
}

func (e *Etcd) List(ctx context.Context) ([]Backend, error) {
	resp, err := e.cli.Get(ctx, etcdPrefix, clientv3.WithPrefix())
	if err != nil {
		return nil, err
	}
	out := make([]Backend, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		var b Backend
		if err := json.Unmarshal(kv.Value, &b); err != nil {
			continue
		}
		out = append(out, b)
	}
	Sort(out)
	return out, nil
}

func (e *Etcd) Watch(ctx context.Context) <-chan View {
	ch := make(chan View, 16)
	go func() {
		defer close(ch)
		for {
			rch := e.cli.Watch(ctx, etcdPrefix, clientv3.WithPrefix())
			for wresp := range rch {
				if wresp.Canceled {
					return
				}
				listCtx, cancel := context.WithTimeout(ctx, time.Second)
				bs, err := e.List(listCtx)
				cancel()
				ch <- View{Backends: bs, Err: err, Source: "etcd watch"}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()
	return ch
}

func (e *Etcd) Close() error { return e.cli.Close() }

var _ Registry = (*Etcd)(nil)
