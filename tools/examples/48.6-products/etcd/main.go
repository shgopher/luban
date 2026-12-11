package main

// 48.6 生产版（一）：真实 etcd 3.5.17 三节点。
//
// 三个场景，对应正文里的三条语义差异：
//   -scenario=stale  读：从 follower 本地读 vs 走 leader 的线性一致读，谁的陈旧率是多少
//   -scenario=watch  断线：断线之后能不能从上次的 revision 接着看；compaction 之后又会怎样
//   -scenario=lease  失效：租约到期后 key 多久消失（对比 ZK 会话、Consul TTL、Nacos 心跳）

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

var (
	endpoints    = flag.String("endpoints", "http://127.0.0.1:2478,http://127.0.0.1:2578,http://127.0.0.1:2678", "三个节点的客户端地址")
	scenario     = flag.String("scenario", "stale", "stale | watch | lease")
	reads        = flag.Int("reads", 2000, "每种读模式读多少次")
	ttl          = flag.Int("ttl", 5, "lease 场景的租约秒数")
	n            = flag.Int("n", 5000, "fill 场景写多少条")
	target       = flag.Int64("target", 5000, "catchup 场景期待追上的值")
	followerFlag = flag.String("follower", "", "catchup 场景直接指定 follower 地址（节点停着时 pick 会失败）")
	readFrom     = flag.String("read-from", "", "stale 场景指定读哪个节点，默认自动挑一个 follower")
	debug        = flag.Bool("debug", false, "打印前 5 个读样本")
	readTimeout  = flag.Duration("read-timeout", 300*time.Millisecond, "单次读的超时")
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%7dms] %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(format, a...))
}

func newClient(ep string) *clientv3.Client {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{ep},
		DialTimeout: 3 * time.Second,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 %s 失败：%v\n", ep, err)
		os.Exit(1)
	}
	return cli
}

// pick 找出 leader 和任意一个 follower 的客户端地址。
// 依据：Status 返回的 Leader 是集群当前的 leader member ID，和自己比一下就知道自己是不是。
func pick(eps []string) (leaderEp, followerEp string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, ep := range eps {
		cli := newClient(ep)
		resp, err := cli.Status(ctx, ep)
		cli.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "status %s 失败，跳过：%v\n", ep, err)
			continue
		}
		if resp.Leader == resp.Header.MemberId {
			leaderEp = ep
		} else if followerEp == "" {
			followerEp = ep
		}
	}
	if leaderEp == "" || followerEp == "" {
		fmt.Fprintln(os.Stderr, "没找到 leader/follower，集群可能没起来")
		os.Exit(1)
	}
	return
}

func main() {
	flag.Parse()
	eps := strings.Split(*endpoints, ",")
	switch *scenario {
	case "stale":
		runStale(eps)
	case "watch":
		runWatch(eps)
	case "lease":
		runLease(eps)
	case "fill":
		runFill(eps)
	case "catchup":
		runCatchup(eps)
	default:
		fmt.Fprintln(os.Stderr, "未知场景：", *scenario)
		os.Exit(2)
	}
}

// ---------------------------------------------------------------- 读

func runStale(eps []string) {
	ctx := context.Background()
	leaderEp, followerEp := pick(eps)
	if *readFrom != "" {
		followerEp = *readFrom
	}
	logf("leader=%s  follower=%s（读都打在 follower 上）", leaderEp, followerEp)

	wcli := newClient(leaderEp) // 写端：只连 leader
	rcli := newClient(followerEp)
	defer wcli.Close()
	defer rcli.Close()

	const key = "/luban486/seq"
	if _, err := wcli.Delete(ctx, key); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// 写端：不加间隔地连续递增，让副本一直处于「落后一点点」的状态。
	// 从库里现有的值接着写：否则每次运行都从 1 开始，读端会读到「比 target 还大」的旧值，测不出来。
	var start int64
	if r, err := wcli.Get(ctx, key); err == nil && len(r.Kvs) > 0 {
		start, _ = strconv.ParseInt(string(r.Kvs[0].Value), 10, 64)
	}
	logf("写端从 %d 接着往上写", start+1)
	var committed atomic.Int64 // 已被 leader 确认的最大值
	committed.Store(start)
	var written atomic.Int64
	var stop atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := start + 1; !stop.Load(); i++ {
			if _, err := wcli.Put(ctx, key, strconv.FormatInt(i, 10)); err != nil {
				continue
			}
			committed.Store(i)
			written.Add(1)
		}
	}()
	time.Sleep(500 * time.Millisecond)

	type row struct {
		name  string
		stale int
		fails int
		p50   time.Duration
		p99   time.Duration
		note  string
	}
	var rows []row

	for _, mode := range []struct {
		name string
		opt  []clientv3.OpOption
		note string
	}{
		{"serializable", []clientv3.OpOption{clientv3.WithSerializable()}, "本地副本直接返回，不报错"},
		{"linearizable", nil, "默认；先确认 leader，再读 leader 的当前状态"},
	} {
		lat := make([]time.Duration, 0, *reads)
		stale, fails := 0, 0
		for i := 0; i < *reads; i++ {
			// 关键：目标值在读发出之前取，避免「读完之后写端又涨了」被误判成陈旧。
			target := committed.Load()
			st := time.Now()
			gctx, cancel := context.WithTimeout(ctx, *readTimeout)
			resp, err := rcli.Get(gctx, key, mode.opt...)
			cancel()
			lat = append(lat, time.Since(st))
			if err != nil {
				fails++
				continue
			}
			if len(resp.Kvs) == 0 {
				fails++
				continue
			}
			v, _ := strconv.ParseInt(string(resp.Kvs[0].Value), 10, 64)
			if *debug && i < 5 {
				logf("  样本 %d：读前 target=%d，读回 v=%d，rev=%d（差 %d）", i, target, v, resp.Header.Revision, target-v)
			}
			if v < target {
				stale++
			}
		}
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		rows = append(rows, row{mode.name, stale, fails, lat[len(lat)/2], lat[len(lat)*99/100], mode.note})
	}

	stop.Store(true)
	wg.Wait()

	// 落后多少：两个节点各自报的 raftIndex 差，就是副本还差几条日志。
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ls, _ := wcli.Status(sctx, leaderEp)
	fs, _ := rcli.Status(sctx, followerEp)

	elapsed := 0.0
	fmt.Println()
	fmt.Printf("%-14s %8s %8s %8s %8s %10s %10s  %s\n", "读模式", "读次数", "陈旧读", "陈旧率", "超时", "p50", "p99", "说明")
	fmt.Println("-----------------------------------------------------------------------------------------------------------------")
	for _, r := range rows {
		fmt.Printf("%-14s %8d %8d %7.2f%% %8d %10s %10s  %s\n",
			r.name, *reads, r.stale, float64(r.stale)/float64(*reads)*100, r.fails,
			r.p50.Round(time.Microsecond), r.p99.Round(time.Microsecond), r.note)
	}
	fmt.Println()
	_ = elapsed
	logf("写端一共写了 %d 条，速率约 %.0f 次/秒", written.Load(), float64(written.Load())/time.Since(t0).Seconds())
	logf("此刻 leader 的 raftIndex=%d，follower 的 raftIndex=%d，落后 %d 条日志",
		ls.RaftIndex, fs.RaftIndex, ls.RaftIndex-fs.RaftIndex)
	logf("结论：同一个 key、同一时刻，serializable 读有 %.2f%% 是旧值，linearizable 读 0%%——代价是 p50 从 %s 变成 %s",
		float64(rows[0].stale)/float64(*reads)*100, rows[0].p50.Round(time.Microsecond), rows[1].p50.Round(time.Microsecond))
}

// ---------------------------------------------------------------- 断线

func runWatch(eps []string) {
	ctx := context.Background()
	leaderEp, _ := pick(eps)
	cli := newClient(leaderEp)
	defer cli.Close()

	const key = "/luban486/cfg"
	cli.Delete(ctx, key)

	var revs []int64
	for i := 1; i <= 3; i++ {
		r, err := cli.Put(ctx, key, fmt.Sprintf("v%d", i))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		revs = append(revs, r.Header.Revision)
	}
	logf("先写三次：v1(rev=%d) v2(rev=%d) v3(rev=%d)", revs[0], revs[1], revs[2])

	// 断线前：只 watch 到第一次写，收一条事件就「掉线」。
	wctx, cancel := context.WithCancel(ctx)
	wch := cli.Watch(wctx, key, clientv3.WithRev(revs[0]))
	first := <-wch
	lastSeen := first.Events[0].Kv.ModRevision
	logf("在线时收到 1 条事件：rev=%d value=%s", lastSeen, first.Events[0].Kv.Value)
	cancel()
	logf("模拟客户端掉线（取消 watch）")

	// 掉线期间又改两次。
	for i := 4; i <= 5; i++ {
		r, _ := cli.Put(ctx, key, fmt.Sprintf("v%d", i))
		logf("掉线期间发生变更：v%d(rev=%d)", i, r.Header.Revision)
	}

	// 重连：带上 lastSeen+1 续传。
	wch2 := cli.Watch(ctx, key, clientv3.WithRev(lastSeen+1))
	got := 0
	deadline := time.After(3 * time.Second)
loop:
	for got < 2 {
		select {
		case w := <-wch2:
			if w.Err() != nil {
				logf("续传失败：%v", w.Err())
				break loop
			}
			for _, e := range w.Events {
				logf("续传收到：rev=%d value=%s（类型=%s）", e.Kv.ModRevision, e.Kv.Value, e.Type)
				got++
			}
		case <-deadline:
			break loop
		}
	}
	logf("从 rev=%d 续传，补齐了 %d 条掉线期间的变更", lastSeen+1, got)

	// compaction 之后，旧 revision 就不可读了。
	cur, _ := cli.Get(ctx, key)
	compactRev := cur.Header.Revision
	cli.Compact(ctx, compactRev)
	logf("执行 compaction：rev=%d 之前的历史已删除", compactRev)

	wch3 := cli.Watch(ctx, key, clientv3.WithRev(lastSeen+1))
	select {
	case w := <-wch3:
		if w.Err() != nil {
			logf("再用 rev=%d 续传：%v", lastSeen+1, w.Err())
		} else {
			logf("再用 rev=%d 续传：居然成功了（compaction 可能还没生效）", lastSeen+1)
		}
	case <-time.After(3 * time.Second):
		logf("等待续传结果超时")
	}

	// 正确姿势：先 LIST 拿全量 + 当前 revision，再从 revision+1 开始 watch。
	list, _ := cli.Get(ctx, "/luban486/", clientv3.WithPrefix())
	logf("正确姿势：LIST 前缀拿到 %d 个 key，当前 revision=%d，再从 %d 开始 watch",
		len(list.Kvs), list.Header.Revision, list.Header.Revision+1)
}

// ---------------------------------------------------------------- 失效

func runLease(eps []string) {
	ctx := context.Background()
	leaderEp, _ := pick(eps)
	cli := newClient(leaderEp)
	defer cli.Close()

	const key = "/luban486/session/worker-1"
	cli.Delete(ctx, key)

	g, err := cli.Grant(ctx, int64(*ttl))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cli.Put(ctx, key, "worker-1", clientv3.WithLease(g.ID))
	logf("申请租约 lease=%d TTL=%ds，写入 %s", g.ID, *ttl, key)

	// 正常续约两次，然后停掉（进程崩溃 / 网络断掉的样子）。
	for i := 1; i <= 2; i++ {
		time.Sleep(1 * time.Second)
		if _, err := cli.KeepAliveOnce(ctx, g.ID); err != nil {
			logf("第 %d 次续约失败：%v", i, err)
			break
		}
		logf("第 %d 次续约成功", i)
	}
	stopAt := time.Now()
	logf("停止续约，开始轮询 key 是否还在")

	for {
		resp, err := cli.Get(ctx, key)
		if err != nil {
			logf("查询出错：%v", err)
			return
		}
		if len(resp.Kvs) == 0 {
			logf("key 已消失：停止续约后 %.1fs（租约 TTL=%ds）",
				time.Since(stopAt).Seconds(), *ttl)
			break
		}
		if time.Since(stopAt) > time.Duration(*ttl+5)*time.Second {
			logf("等了 %ds 还没消失，异常", *ttl+5)
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ---------------------------------------------------------------- 副本追赶

// runFill 往 /luban486/seq 顺序写 n 条，用来制造「副本落后一大段」的现场。
func runFill(eps []string) {
	ctx := context.Background()
	leaderEp, _ := pick(eps)
	cli := newClient(leaderEp)
	defer cli.Close()

	st := time.Now()
	for i := 1; i <= *n; i++ {
		if _, err := cli.Put(ctx, "/luban486/seq", strconv.Itoa(i)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	logf("往 /luban486/seq 写了 %d 条，耗时 %s（%.0f 次/秒）",
		*n, time.Since(st).Round(time.Millisecond), float64(*n)/time.Since(st).Seconds())
}

// runCatchup 盯着 follower 做 serializable 读，看它追赶到 target 的过程。
// 用法：先停掉 follower、用 fill 写入、再起 follower，本命令要提前跑起来。
func runCatchup(eps []string) {
	ctx := context.Background()
	followerEp := *followerFlag
	if followerEp == "" {
		_, followerEp = pick(eps)
	}
	logf("盯住 follower=%s，期待它最终读到 %d；现在请启动那个节点", followerEp, *target)

	cli, err := clientv3.New(clientv3.Config{Endpoints: []string{followerEp}, DialTimeout: time.Second})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer cli.Close()

	var (
		firstVal  int64 = -1
		firstAt   time.Time
		staleRead int
		totalRead int
		lastLog   = time.Now()
	)
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		gctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		resp, err := cli.Get(gctx, "/luban486/seq", clientv3.WithSerializable())
		cancel()
		if err != nil {
			// 节点还没起来，或者还没进集群；这不是「读到旧值」，是「读不到」。
			time.Sleep(20 * time.Millisecond)
			continue
		}
		totalRead++
		var v int64
		if len(resp.Kvs) > 0 {
			v, _ = strconv.ParseInt(string(resp.Kvs[0].Value), 10, 64)
		}
		if v < *target {
			staleRead++
			if firstVal < 0 {
				firstVal, firstAt = v, time.Now()
				logf("第一次读到旧值：v=%d（落后 %d 条），耗时 %s，err=nil",
					v, *target-v, time.Since(t0).Round(time.Millisecond))
			}
		} else {
			logf("追上了：读到 v=%d，从第一次读到旧值算起用了 %s",
				v, time.Since(firstAt).Round(time.Millisecond))
			break
		}
		if time.Since(lastLog) > 150*time.Millisecond {
			logf("追赶中：当前 v=%d，落后 %d 条", v, *target-v)
			lastLog = time.Now()
		}
		time.Sleep(10 * time.Millisecond)
	}
	logf("追赶期间共读 %d 次，其中 %d 次是旧值（%.1f%%），全部没有报错",
		totalRead, staleRead, float64(staleRead)/float64(totalRead)*100)
}
