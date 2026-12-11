// 生产版：同一套四种用法，换成真实 etcd 3.5.17（内嵌单节点，真 Raft、真 MVCC、
// 真 watch 流、真租约），用真实 revision 当版本号，用 revision 当 fencing token。
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"go.etcd.io/etcd/api/v3/version"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/server/v3/embed"
	"go.uber.org/zap"
)

type logger struct{ t0 time.Time }

func (l *logger) section(t string) { fmt.Printf("\n=== %s ===\n", t) }
func (l *logger) f(format string, args ...any) {
	fmt.Printf("[%6.0fms] %s\n", float64(time.Since(l.t0).Microseconds())/1000.0, fmt.Sprintf(format, args...))
}

func must(args ...any) {
	for _, a := range args {
		if err, ok := a.(error); ok && err != nil {
			panic(err)
		}
	}
}

// token 定长补零：etcd 事务只能按字符串比大小，定长之后字典序才等于数值序
func token(rev int64) string { return fmt.Sprintf("%020d", rev) }

func main() {
	log := &logger{t0: time.Now()}
	dir, err := os.MkdirTemp("", "overview48-*")
	must(err)
	defer os.RemoveAll(dir)

	cu, _ := url.Parse("http://127.0.0.1:12389")
	pu, _ := url.Parse("http://127.0.0.1:12390")
	cfg := embed.NewConfig()
	cfg.Dir = dir
	cfg.Name = "overview"
	cfg.ListenClientUrls = []url.URL{*cu}
	cfg.AdvertiseClientUrls = []url.URL{*cu}
	cfg.ListenPeerUrls = []url.URL{*pu}
	cfg.AdvertisePeerUrls = []url.URL{*pu}
	cfg.InitialCluster = cfg.InitialClusterFromName(cfg.Name)
	cfg.LogLevel = "error"
	cfg.Logger = "zap"
	cfg.UnsafeNoFsync = true // 示例为了快；生产 etcd 绝不能关 fsync

	emb, err := embed.StartEtcd(cfg)
	must(err)
	defer emb.Close()
	select {
	case <-emb.Server.ReadyNotify():
	case <-time.After(15 * time.Second):
		panic("etcd 15s 内未就绪")
	}

	cli, err := clientv3.New(clientv3.Config{
		Endpoints: []string{"127.0.0.1:12389"}, DialTimeout: 3 * time.Second, Logger: zap.NewNop(),
	})
	must(err)
	defer cli.Close()
	ctx := context.Background()
	log.f("etcd %s 就绪（内嵌单节点，127.0.0.1:12389）", version.Version)

	log.section("场景 0：配置 = 有 revision 的 key")
	r1, err := cli.Put(ctx, "cfg/prod/order/timeout", "500ms")
	must(err)
	r2, err := cli.Put(ctx, "cfg/prod/order/timeout", "5000ms")
	must(err)
	log.f("写入 v1 → revision %d；写入 v2 → revision %d", r1.Header.Revision, r2.Header.Revision)
	old, err := cli.Get(ctx, "cfg/prod/order/timeout", clientv3.WithRev(r1.Header.Revision))
	must(err)
	log.f("按 revision %d 读，仍取回旧值 %q（MVCC 保历史，压缩后才失效）", r1.Header.Revision, old.Kvs[0].Value)

	log.section("场景 1：watch 从某个 revision 往后推")
	wctx, wcancel := context.WithCancel(ctx)
	w := cli.Watch(wctx, "cfg/prod/order/", clientv3.WithPrefix(), clientv3.WithRev(r2.Header.Revision+1))
	time.Sleep(300 * time.Millisecond) // 先订阅、再发布；反过来就会漏掉发布那一刻
	r3, err := cli.Put(ctx, "cfg/prod/order/timeout", "800ms")
	must(err)
	ev := <-w
	log.f("写入 revision %d → watch 收到 revision %d，值=%s", r3.Header.Revision, ev.Events[0].Kv.ModRevision, ev.Events[0].Kv.Value)
	wcancel()

	log.section("场景 2：租约 = 会自己消失的地址")
	lease, err := cli.Grant(ctx, 2)
	must(err)
	log.f("申请租约 %x，TTL %ds", lease.ID, lease.TTL)
	rr, err := cli.Put(ctx, "svc/order/10.0.0.7:8080", "passing", clientv3.WithLease(lease.ID))
	must(err)
	t0 := time.Now()
	log.f("实例带着租约写入 → revision %d；目录里此刻 %d 条", rr.Header.Revision, count(ctx, cli, "svc/order/"))
	for count(ctx, cli, "svc/order/") > 0 && time.Since(t0) < 6*time.Second {
		time.Sleep(100 * time.Millisecond)
	}
	log.f("%.1fs 后（全程没续约）：目录里 %d 条——etcd 自己删的，没有外部清理任务", time.Since(t0).Seconds(), count(ctx, cli, "svc/order/"))

	log.section("场景 3：锁 + fencing，旧持有者的写被存储拒收")
	la, err := cli.Grant(ctx, 2)
	must(err)
	tx, err := cli.Txn(ctx).
		If(clientv3.Compare(clientv3.CreateRevision("lock/inventory"), "=", 0)).
		Then(clientv3.OpPut("lock/inventory", "A", clientv3.WithLease(la.ID))).
		Commit()
	must(err)
	if !tx.Succeeded {
		panic("A 没能加锁")
	}
	tokA := tx.Header.Revision
	log.f("A 加锁成功（CreateRevision=0 的事务），token=revision %d，租约 2s", tokA)

	_, err = cli.Revoke(ctx, la.ID) // A 进程挂掉：租约吊销，锁 key 一起消失
	must(err)
	log.f("A 挂掉、租约吊销 → lock/inventory 已被 etcd 删除，锁 key 剩 %d 条", count(ctx, cli, "lock/"))

	lb, err := cli.Grant(ctx, 2)
	must(err)
	tx2, err := cli.Txn(ctx).
		If(clientv3.Compare(clientv3.CreateRevision("lock/inventory"), "=", 0)).
		Then(clientv3.OpPut("lock/inventory", "B", clientv3.WithLease(lb.ID))).
		Commit()
	must(err)
	if !tx2.Succeeded {
		panic("B 没能加锁")
	}
	tokB := tx2.Header.Revision
	log.f("B 加锁成功，token=revision %d（比 A 大）", tokB)

	// 护栏 key 初始化为 0，之后只接受更大的号
	_, err = cli.Put(ctx, "fence/inventory/1001", token(0))
	must(err)
	okB, err := guardedWrite(ctx, cli, tokB, "inventory/1001", "扣 1 件（来自 B）")
	must(err)
	log.f("B 写 token=%s → %v", token(tokB), okB)
	okA, err := guardedWrite(ctx, cli, tokA, "inventory/1001", "扣 1 件（来自 A）")
	must(err)
	log.f("A 醒来后补写 token=%s → %v（事务比较失败，存储端拒收）", token(tokA), okA)
	log.f("库存最终值 = %s", get(ctx, cli, "inventory/1001"))

	log.section("场景 4：watch 断线，接着上次的 revision 续")
	w2ctx, w2cancel := context.WithCancel(ctx)
	w2 := cli.Watch(w2ctx, "cfg/prod/order/", clientv3.WithPrefix(), clientv3.WithRev(r3.Header.Revision+1))
	time.Sleep(300 * time.Millisecond)
	r4, err := cli.Put(ctx, "cfg/prod/order/retry", "2")
	must(err)
	e4 := <-w2
	log.f("在线时写入 revision %d → 收到 revision %d", r4.Header.Revision, e4.Events[0].Kv.ModRevision)
	w2cancel() // 模拟连接断开
	r5, err := cli.Put(ctx, "cfg/prod/order/retry", "5")
	must(err)
	log.f("断线期间又写入 revision %d（这条没人收到）", r5.Header.Revision)
	w3ctx, w3cancel := context.WithCancel(ctx)
	w3 := cli.Watch(w3ctx, "cfg/prod/order/", clientv3.WithPrefix(), clientv3.WithRev(e4.Events[0].Kv.ModRevision+1))
	e5 := <-w3
	log.f("从 revision %d 续上 → 立刻补收到 revision %d，值=%s", e4.Events[0].Kv.ModRevision+1, e5.Events[0].Kv.ModRevision, e5.Events[0].Kv.Value)
	w3cancel()

	log.section("小结")
	log.f("同一套原语（revision + lease + txn），四种用法在真实组件上成立")
}

// guardedWrite：只有携带的号大于存储里已接受的最大号，才允许写
func guardedWrite(ctx context.Context, cli *clientv3.Client, tok int64, key, val string) (bool, error) {
	resp, err := cli.Txn(ctx).
		If(clientv3.Compare(clientv3.Value("fence/"+key), "<", token(tok))).
		Then(
			clientv3.OpPut("fence/"+key, token(tok)),
			clientv3.OpPut(key, val),
		).Commit()
	if err != nil {
		return false, err
	}
	return resp.Succeeded, nil
}

func count(ctx context.Context, cli *clientv3.Client, prefix string) int64 {
	resp, err := cli.Get(ctx, prefix, clientv3.WithPrefix(), clientv3.WithCountOnly())
	must(err)
	return resp.Count
}

func get(ctx context.Context, cli *clientv3.Client, key string) string {
	resp, err := cli.Get(ctx, key)
	must(err)
	if len(resp.Kvs) == 0 {
		return "（不存在）"
	}
	return string(resp.Kvs[0].Value)
}
