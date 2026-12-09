package main

import (
	"fmt"
	"net/url"
	"os"
	"time"

	"go.etcd.io/etcd/server/v3/embed"
)

// Etcd 是一个真实的单节点 etcd：真实 Raft、真实 MVCC、真实 watch 流，
// 只是把进程内嵌进了示例，省掉下载二进制。端口固定，重启后数据还在。
type Etcd struct {
	dir    string
	emb    *embed.Etcd
	addr   string
	closed bool
}

func StartEtcd(dir string) (*Etcd, error) {
	cu, _ := url.Parse("http://127.0.0.1:12379")
	pu, _ := url.Parse("http://127.0.0.1:12380")
	cfg := embed.NewConfig()
	cfg.Dir = dir
	cfg.Name = "cfgcenter"
	cfg.ListenClientUrls = []url.URL{*cu}
	cfg.AdvertiseClientUrls = []url.URL{*cu}
	cfg.ListenPeerUrls = []url.URL{*pu}
	cfg.AdvertisePeerUrls = []url.URL{*pu}
	cfg.InitialCluster = cfg.InitialClusterFromName(cfg.Name)
	cfg.LogLevel = "error"
	cfg.Logger = "zap"
	// 示例为了在笔记本上跑得快，关掉 fsync；生产 etcd 绝不能关。
	cfg.UnsafeNoFsync = true

	emb, err := embed.StartEtcd(cfg)
	if err != nil {
		return nil, err
	}
	select {
	case <-emb.Server.ReadyNotify():
		return &Etcd{dir: dir, emb: emb, addr: "127.0.0.1:12379"}, nil
	case <-time.After(15 * time.Second):
		emb.Close()
		return nil, fmt.Errorf("etcd 15s 内未就绪")
	}
}

func (e *Etcd) Stop() {
	if e.closed {
		return
	}
	e.closed = true
	e.emb.Close()
	time.Sleep(300 * time.Millisecond) // 等端口释放，模拟真实重启
}

func (e *Etcd) Restart() (*Etcd, error) {
	e.Stop()
	return StartEtcd(e.dir)
}

func tempDir() string {
	d, err := os.MkdirTemp("", "cfgcenter-*")
	if err != nil {
		panic(err)
	}
	return d
}
