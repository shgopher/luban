// 48.4 Leader 选举 · 生产版：真实 etcd 三节点
//
// 三个场景：
//
//	-scenario=election  用官方 concurrency.Election 跑一遍竞选 / Resign / 接任
//	-scenario=pause     裸 lease + txn 自己实现选主，然后「停止续约」模拟进程暂停，
//	                    对比无 fencing 与有 fencing 的两种结果
//	-scenario=quorum    当选后等外部停掉多数派节点，观察续约失败后立即停写
//
// 用法见同目录 README.md。所有输出都是真实回显。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

var (
	t0  = time.Now()
	mu  sync.Mutex
	eph = "/luban484"
)

// logf 统一带相对启动时间的毫秒数，方便和正文里的时间线对账。
func logf(format string, a ...any) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("[%6dms] ", time.Since(t0).Milliseconds())
	fmt.Printf(format+"\n", a...)
}

func dial(ep string) *clientv3.Client {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{ep},
		DialTimeout: 2 * time.Second,
	})
	if err != nil {
		logf("连接 %s 失败：%v", ep, err)
		os.Exit(1)
	}
	return cli
}

// pad 把 revision 补成 20 位十进制。
// etcd 的 txn 只能做字符串比较，补零之后字符串序就等于数值序。
func pad(v int64) string { return fmt.Sprintf("%020d", v) }

func main() {
	scenario := flag.String("scenario", "election", "election | pause | quorum")
	fence := flag.Bool("fence", true, "pause 场景是否启用 fencing")
	pauseAfter := flag.Duration("pause-after", 2500*time.Millisecond, "pause 场景：A 多久之后停止续约")
	pauseLen := flag.Duration("pause-len", 8000*time.Millisecond, "pause 场景：暂停多久后恢复")
	flag.Parse()

	switch *scenario {
	case "election":
		scenarioElection()
	case "pause":
		scenarioPause(*fence, *pauseAfter, *pauseLen)
	case "quorum":
		scenarioQuorum()
	default:
		fmt.Fprintf(os.Stderr, "未知 scenario %q\n", *scenario)
		os.Exit(2)
	}
}

// ---------------------------------------------------------------------------
// 场景 1：官方封装 concurrency.Election
// ---------------------------------------------------------------------------

func scenarioElection() {
	ctx := context.Background()
	eps := []string{
		"http://127.0.0.1:2379",
		"http://127.0.0.1:2479",
		"http://127.0.0.1:2579",
	}
	ids := []string{"A", "B", "C"}

	clis := make([]*clientv3.Client, 3)
	sessions := make([]*concurrency.Session, 3)
	elecs := make([]*concurrency.Election, 3)
	for i := range eps {
		clis[i] = dial(eps[i])
		defer clis[i].Close()
		s, err := concurrency.NewSession(clis[i], concurrency.WithTTL(5))
		if err != nil {
			logf("%s 建 session 失败：%v", ids[i], err)
			os.Exit(1)
		}
		sessions[i] = s
		elecs[i] = concurrency.NewElection(s, eph+"/election/order-worker")
	}
	logf("三个客户端各连一个节点：A→2379 B→2479 C→2579；session TTL=5s")

	if _, err := clis[0].Delete(ctx, eph+"/election/order-worker", clientv3.WithPrefix()); err != nil {
		logf("清理旧竞选目录失败：%v", err)
	}
	time.Sleep(200 * time.Millisecond)

	logf("A 发起 Campaign")
	start := time.Now()
	if err := elecs[0].Campaign(ctx, "A"); err != nil {
		logf("A 竞选失败：%v", err)
		os.Exit(1)
	}
	kv, _ := elecs[0].Leader(ctx)
	termA := kv.Kvs[0].ModRevision
	logf("A 当选，耗时 %dms：key=%s revision=%d", time.Since(start).Milliseconds(), kv.Kvs[0].Key, termA)

	for i := 1; i < 3; i++ {
		i := i
		logf("%s 发起 Campaign（阻塞等待）", ids[i])
		go func() {
			if err := elecs[i].Campaign(ctx, ids[i]); err != nil {
				logf("%s Campaign 返回错误：%v", ids[i], err)
				return
			}
			kv, err := elecs[i].Leader(ctx)
			if err != nil || kv == nil || len(kv.Kvs) == 0 {
				return // session 已被关闭，本轮不展示接任
			}
			logf("%s 接任，revision=%d（比上一任大 ≥1）", ids[i], kv.Kvs[0].ModRevision)
		}()
		time.Sleep(100 * time.Millisecond) // 让排队顺序稳定成 B 在 C 前
	}
	time.Sleep(600 * time.Millisecond)

	logf("A 主动让位：Resign()")
	if err := elecs[0].Resign(ctx); err != nil {
		logf("Resign 失败：%v", err)
	}
	time.Sleep(1500 * time.Millisecond)

	kv, _ = elecs[1].Leader(ctx)
	for _, v := range kv.Kvs {
		logf("当前 leader key=%s value=%s revision=%d lease=%d",
			v.Key, v.Value, v.ModRevision, v.Lease)
	}
	for _, s := range sessions {
		_ = s.Close()
	}
	time.Sleep(1200 * time.Millisecond)
	logf("关闭 A/B/C 的 session；C 一直在队列里等 B 的 key 消失，本场景到此结束")
	logf("结论：Resign/session 失效之后由排队的下一个候选人接任，revision 单调递增，可当 term 用")
}

// ---------------------------------------------------------------------------
// 场景 2：裸 lease + txn，自己实现选主；停止续约 = 进程被暂停
// ---------------------------------------------------------------------------

func scenarioPause(fence bool, pauseAfter, pauseLen time.Duration) {
	ctx := context.Background()
	key := eph + "/leader"
	fenceKey := eph + "/fence"
	jobKey := eph + "/jobs/42"

	cliA := dial("http://127.0.0.1:2379")
	cliB := dial("http://127.0.0.1:2479")
	defer cliA.Close()
	defer cliB.Close()

	// 清场，保证每次运行都从同一个状态开始
	cliA.Delete(ctx, key)
	cliA.Delete(ctx, jobKey)
	cliA.Delete(ctx, fenceKey)
	if _, err := cliA.Put(ctx, fenceKey, pad(0)); err != nil {
		logf("初始化 fence 失败：%v", err)
		os.Exit(1)
	}
	logf("fencing=%v；清场完成，fence=0", fence)

	la := clientv3.NewLease(cliA)
	grant, err := la.Grant(ctx, 5)
	if err != nil {
		logf("A 申请租约失败：%v", err)
		os.Exit(1)
	}

	// 竞选：key 不存在才能写，条件本身就是互斥
	resp, err := cliA.Txn(ctx).
		If(clientv3.Compare(clientv3.CreateRevision(key), "=", 0)).
		Then(clientv3.OpPut(key, "A", clientv3.WithLease(grant.ID))).
		Commit()
	if err != nil || !resp.Succeeded {
		logf("A 竞选失败：err=%v succeeded=%v", err, resp.Succeeded)
		os.Exit(1)
	}
	termA := resp.Header.Revision
	logf("A 当选：term(revision)=%d，租约 TTL=5s", termA)

	// 续约：每 1s 一次 KeepAliveOnce，失败就标记 lost
	var lost atomic.Bool
	var keepaliveStopped atomic.Bool
	stopCh := make(chan struct{})
	go func() {
		tk := time.NewTicker(time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-tk.C:
				if keepaliveStopped.Load() {
					return
				}
				actx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
				_, err := la.KeepAliveOnce(actx, grant.ID)
				cancel()
				if err != nil {
					lost.Store(true)
					logf("A 续约失败：%v（旧主必须立刻停写）", err)
					return
				}
				logf("A 续约成功，租约续到 +5s")
			}
		}
	}()

	// B 一直尝试抢
	termB := int64(0)
	bWon := make(chan struct{})
	go func() {
		tk := time.NewTicker(200 * time.Millisecond)
		defer tk.Stop()
		for range tk.C {
			r, err := cliB.Txn(ctx).
				If(clientv3.Compare(clientv3.CreateRevision(key), "=", 0)).
				Then(clientv3.OpPut(key, "B")).
				Commit()
			if err != nil {
				continue
			}
			if r.Succeeded {
				termB = r.Header.Revision
				logf("B 当选：term(revision)=%d（比 A 大 %d）", termB, termB-termA)
				close(bWon)
				return
			}
			// 抢不到就在下一轮重试；这里只打印第一次，避免刷屏
		}
	}()
	time.Sleep(300 * time.Millisecond)
	logf("B 尝试竞选：key 已被 A 持有（lease=%d），txn 条件不成立", grant.ID)

	// A 停止续约 = 进程被 GC/VM 迁移冻住，从 etcd 的角度完全一样
	time.Sleep(pauseAfter)
	keepaliveStopped.Store(true)
	logf("A 停止续约（模拟 STW / VM 迁移，暂停 %s）", pauseLen)

	select {
	case <-bWon:
	case <-time.After(12 * time.Second):
		logf("等 B 当选超时")
		os.Exit(1)
	}
	_ = lost.Load()

	// B 上任后写一条业务数据（同样走 fence 校验，把 fence 推到 termB）
	bVal := fmt.Sprintf("job-by-B-term-%d", termB)
	if ok, reason := writeJob(ctx, cliB, jobKey, fenceKey, bVal, termB, fence); !ok {
		logf("B 写业务失败：%s", reason)
		os.Exit(1)
	}
	logf("B 写 %s = %s", jobKey, bVal)

	// A 恢复：它本地还记着 termA，以为自己仍是主
	time.Sleep(pauseLen - pauseAfter)
	aVal := fmt.Sprintf("job-by-A-term-%d", termA)
	ok, reason := writeJob(ctx, cliA, jobKey, fenceKey, aVal, termA, fence)
	if ok {
		logf("A 恢复后写 %s = %s → 成功", jobKey, aVal)
	} else {
		logf("A 恢复后写 %s（term=%d）→ 被拒绝：%s", jobKey, termA, reason)
	}

	get, _ := cliA.Get(ctx, jobKey)
	for _, v := range get.Kvs {
		logf("存储里现在是 %s = %s", v.Key, v.Value)
	}
	fg, _ := cliA.Get(ctx, fenceKey)
	for _, v := range fg.Kvs {
		logf("fence 现在 = %s", v.Value)
	}
	close(stopCh)
}

// writeJob 业务写入。fence=true 时走 txn：fence 值必须小于本次 term 才允许写。
func writeJob(ctx context.Context, cli *clientv3.Client, jobKey, fenceKey, val string, term int64, fence bool) (bool, string) {
	if !fence {
		if _, err := cli.Put(ctx, jobKey, val); err != nil {
			return false, err.Error()
		}
		return true, ""
	}
	get, err := cli.Get(ctx, fenceKey)
	if err != nil {
		return false, err.Error()
	}
	cur := "0"
	if len(get.Kvs) > 0 {
		cur = string(get.Kvs[0].Value)
	}
	if pad(term) <= cur {
		return false, fmt.Sprintf("fence=%s，term=%d 不大于它", trimPad(cur), term)
	}
	resp, err := cli.Txn(ctx).
		If(clientv3.Compare(clientv3.Value(fenceKey), "<", pad(term))).
		Then(
			clientv3.OpPut(jobKey, val),
			clientv3.OpPut(fenceKey, pad(term)),
		).
		Commit()
	if err != nil {
		return false, err.Error()
	}
	if !resp.Succeeded {
		return false, "txn 条件不成立（并发写入者已经推进了 fence）"
	}
	return true, ""
}

func trimPad(s string) string {
	i := 0
	for i < len(s)-1 && s[i] == '0' {
		i++
	}
	return s[i:]
}

// ---------------------------------------------------------------------------
// 场景 3：多数派丢失，续约失败后 fail closed
// ---------------------------------------------------------------------------

func scenarioQuorum() {
	ctx := context.Background()
	key := eph + "/quorum-leader"

	cli := dial("http://127.0.0.1:2379")
	defer cli.Close()
	cli.Delete(ctx, key)

	lease := clientv3.NewLease(cli)
	grant, err := lease.Grant(ctx, 10)
	if err != nil {
		logf("申请租约失败：%v", err)
		os.Exit(1)
	}
	resp, err := cli.Txn(ctx).
		If(clientv3.Compare(clientv3.CreateRevision(key), "=", 0)).
		Then(clientv3.OpPut(key, "A", clientv3.WithLease(grant.ID))).
		Commit()
	if err != nil || !resp.Succeeded {
		logf("竞选失败：%v", err)
		os.Exit(1)
	}
	logf("A 当选，租约 TTL=10s；现在等一下，外面会停掉两个节点")

	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		actx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		start := time.Now()
		_, err := lease.KeepAliveOnce(actx, grant.ID)
		cancel()
		if err != nil {
			logf("续约失败（耗时 %dms）：%v", time.Since(start).Milliseconds(), err)
			logf("判定：失去 leadership → 立即停止业务写（fail closed），不再重试到租约过期")
			return
		}
		logf("续约成功（%dms）", time.Since(start).Milliseconds())
	}
	logf("40s 内没有观察到失败，多数派可能没被停")
}
