// 生产版：真实 etcd 3.5.17 上的 watch 客户端。
// 核心是 run 里那个不会退出的循环：LIST 拿锚点 → WATCH → 断了退避重连 → 撞上 ErrCompacted 就重新 LIST。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"go.etcd.io/etcd/api/v3/v3rpc/rpctypes"
	clientv3 "go.etcd.io/etcd/client/v3"
)

var start = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%7dms] ", time.Since(start).Milliseconds())
	fmt.Printf(format+"\n", a...)
}

type consumer struct {
	cli     *clientv3.Client
	prefix  string
	revFile string

	mu        sync.Mutex
	cache     map[string]string
	rev       int64 // 已处理到的 revision，必须持久化
	resyncs   int   // LIST 次数
	applied   int   // 真正应用的事件数
	delivered chan clientv3.Event
	stop      context.CancelFunc
}

func (c *consumer) saveRev() {
	tmp := c.revFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(fmt.Sprint(c.rev)), 0o644); err != nil {
		logf("!! 持久化 revision 失败: %v", err)
		return
	}
	_ = os.Rename(tmp, c.revFile) // 先写临时文件再改名：掉电不会留下半个数字
}

func (c *consumer) loadRev() int64 {
	b, err := os.ReadFile(c.revFile)
	if err != nil {
		return 0
	}
	var v int64
	fmt.Sscan(string(b), &v)
	return v
}

// relist 是全量对账：重建缓存，并把 revision 换成快照的 revision。
func (c *consumer) relist(ctx context.Context) error {
	resp, err := c.cli.Get(ctx, c.prefix, clientv3.WithPrefix())
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.cache = make(map[string]string, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		c.cache[string(kv.Key)] = string(kv.Value)
	}
	c.rev = resp.Header.Revision
	c.resyncs++
	c.mu.Unlock()
	c.saveRev()
	logf("LIST 完成：%d 个 key，快照 revision=%d，接着从 rev=%d watch",
		len(resp.Kvs), resp.Header.Revision, resp.Header.Revision+1)
	return nil
}

// watch 从 from 开始看；返回错误表示需要上层决定「续传还是重来」。
func (c *consumer) watch(ctx context.Context, from int64) error {
	wch := c.cli.Watch(ctx, c.prefix, clientv3.WithPrefix(), clientv3.WithRev(from))
	for wr := range wch {
		if wr.Canceled {
			return wr.Err() // 压缩、中断、权限，都在这里冒出来
		}
		for _, ev := range wr.Events {
			c.mu.Lock()
			if ev.Type == clientv3.EventTypeDelete {
				delete(c.cache, string(ev.Kv.Key))
			} else {
				c.cache[string(ev.Kv.Key)] = string(ev.Kv.Value)
			}
			c.rev = ev.Kv.ModRevision
			c.applied++
			c.mu.Unlock()
			c.saveRev()
			logf("收到 rev=%d %-6s %s=%s", ev.Kv.ModRevision, ev.Type, ev.Kv.Key, ev.Kv.Value)
			select {
			case c.delivered <- *ev:
			default:
			}
		}
	}
	return io.EOF
}

func backoff(attempt int) time.Duration {
	d := 100 * time.Millisecond << uint(attempt) // 100ms, 200ms, 400ms ...
	if d > 2*time.Second {
		d = 2 * time.Second
	}
	return d + time.Duration(rand.Int63n(int64(d)/5)) // ±20% 抖动：避免所有客户端同时重连
}

// run 就是生产上要抄的那段：一个不会自己退出的循环。
func (c *consumer) run(ctx context.Context, listOnStart bool) {
	if listOnStart {
		if rev := c.loadRev(); rev > 0 {
			logf("进程启动：磁盘上的 last revision=%d（仍先 LIST 一次，因为停机期间可能已经丢事件）", rev)
		}
		if err := c.relist(ctx); err != nil {
			logf("首次 LIST 失败: %v", err)
			return
		}
	} else {
		c.mu.Lock()
		c.rev = c.loadRev()
		c.mu.Unlock()
		logf("从磁盘恢复 last revision=%d，直接从 rev=%d 续传（刻意不 LIST，验证历史能不能补）",
			c.rev, c.rev+1)
	}

	attempt := 0
	for ctx.Err() == nil {
		c.mu.Lock()
		from := c.rev + 1
		c.mu.Unlock()

		err := c.watch(ctx, from)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, rpctypes.ErrCompacted) {
			logf("rev=%d 已被压缩（ErrCompacted）→ 续传不可能，回到 LIST", from)
			if err := c.relist(ctx); err != nil {
				logf("LIST 失败: %v，%s 后重试", err, backoff(attempt))
				time.Sleep(backoff(attempt))
				attempt++
				continue
			}
			attempt = 0
			continue
		}
		d := backoff(attempt)
		logf("watch 中断: %v → %s 后从 rev=%d 重连（第 %d 次退避）", err, d, from, attempt+1)
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return
		}
		attempt++
	}
}

func (c *consumer) start(parent context.Context, listOnStart bool) context.CancelFunc {
	ctx, cancel := context.WithCancel(parent)
	c.stop = cancel
	go c.run(ctx, listOnStart)
	return cancel
}

func (c *consumer) waitEvents(n int, timeout time.Duration) {
	deadline := time.After(timeout)
	for i := 0; i < n; i++ {
		select {
		case <-c.delivered:
		case <-deadline:
			logf("!! 只等到 %d 个事件，期望 %d 个", i, n)
			return
		}
	}
}

func (c *consumer) finish(note string) {
	if c.stop != nil {
		c.stop() // 主动收尾：让 run 安静退出，别把「进程结束」误报成一次断线
	}
	time.Sleep(200 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	logf("汇总：%s 送达 %d 条，LIST %d 次，缓存 %d 个 key，last revision=%d",
		note, c.applied, c.resyncs, len(c.cache), c.rev)
}

func (c *consumer) summary(note string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	logf("汇总：%s 送达 %d 条，LIST %d 次，缓存 %d 个 key，last revision=%d",
		note, c.applied, c.resyncs, len(c.cache), c.rev)
}

func put(ctx context.Context, cli *clientv3.Client, k, v string) {
	_, _ = cli.Put(ctx, k, v)
}

func main() {
	ep := flag.String("endpoints", "127.0.0.1:3379", "etcd 客户端地址")
	scenario := flag.String("scenario", "basic", "basic|resume|compacted|restart")
	flag.Parse()

	cli, err := clientv3.New(clientv3.Config{Endpoints: []string{*ep}, DialTimeout: 3 * time.Second})
	if err != nil {
		logf("连接 etcd 失败: %v", err)
		os.Exit(1)
	}
	defer cli.Close()

	dir, _ := os.MkdirTemp("", "luban485")
	defer os.RemoveAll(dir)

	c := &consumer{
		cli: cli, prefix: "/watch-demo",
		revFile:   filepath.Join(dir, "last_rev"),
		cache:     map[string]string{},
		delivered: make(chan clientv3.Event, 1024),
	}
	ctx := context.Background()
	_, _ = cli.Delete(ctx, c.prefix, clientv3.WithPrefix())

	switch *scenario {
	case "basic":
		c.start(ctx, true)
		time.Sleep(400 * time.Millisecond)
		for _, kv := range [][2]string{{"timeout", "2s"}, {"retry", "3"}, {"timeout", "5s"}, {"burst", "on"}} {
			put(ctx, cli, c.prefix+"/order/"+kv[0], kv[1])
			time.Sleep(100 * time.Millisecond)
		}
		c.waitEvents(4, 5*time.Second)
		c.finish("4 次写入")

	case "resume":
		stop := c.start(ctx, true)
		time.Sleep(400 * time.Millisecond)
		put(ctx, cli, c.prefix+"/a", "1")
		put(ctx, cli, c.prefix+"/b", "2")
		c.waitEvents(2, 5*time.Second)
		c.mu.Lock()
		last := c.rev
		c.mu.Unlock()
		stop() // 客户端退出：从这里开始没人收事件
		logf("—— 客户端下线，last revision=%d ——", last)
		time.Sleep(200 * time.Millisecond)
		for _, kv := range [][2]string{{"c", "3"}, {"a", "4"}, {"d", "5"}} {
			put(ctx, cli, c.prefix+"/"+kv[0], kv[1])
		}
		logf("—— 下线期间写入 3 条，客户端重启 ——")
		c.start(ctx, false)
		time.Sleep(1500 * time.Millisecond)
		c.finish("下线前后共 5 次写入")

	case "compacted":
		stop := c.start(ctx, true)
		time.Sleep(400 * time.Millisecond)
		for i := 1; i <= 5; i++ {
			put(ctx, cli, fmt.Sprintf("%s/item/%d", c.prefix, i), "v1")
			time.Sleep(50 * time.Millisecond)
		}
		c.waitEvents(5, 5*time.Second)
		c.mu.Lock()
		last := c.rev
		c.mu.Unlock()
		stop()
		logf("—— 停掉 watch，last revision=%d ——", last)

		for i := 6; i <= 7; i++ { // 下线期间照常有写入
			put(ctx, cli, fmt.Sprintf("%s/item/%d", c.prefix, i), "v1")
		}
		st, _ := cli.Get(ctx, c.prefix, clientv3.WithPrefix())
		_, err := cli.Compact(ctx, st.Header.Revision) // 等价于 auto-compaction 追上了这个客户端
		logf("下线期间写了 item/6、item/7，再把 revision<=%d 的历史全部压缩: %v", st.Header.Revision, err)
		logf("—— 客户端拿 last+1=rev%d 重连 ——", last+1)
		c.start(ctx, false)
		time.Sleep(1200 * time.Millisecond)
		put(ctx, cli, c.prefix+"/item/8", "v1")
		time.Sleep(1200 * time.Millisecond)
		c.finish("压缩前 5 次 + 下线期间 2 次 + 恢复后 1 次写入")

	case "restart":
		c.start(ctx, true)
		time.Sleep(500 * time.Millisecond)
		put(ctx, cli, c.prefix+"/before", "1")
		logf("—— 执行 docker restart etcd485（本场景需要 docker）——")
		if err := exec.Command("docker", "restart", "etcd485").Run(); err != nil {
			logf("docker restart 失败: %v", err)
		}
		for i := 0; i < 30; i++ { // etcd 不在的时候写入会失败，等它回来再补这一次写
			time.Sleep(500 * time.Millisecond)
			pctx, cancel := context.WithTimeout(ctx, time.Second)
			_, err := cli.Put(pctx, c.prefix+"/after", "2")
			cancel()
			if err == nil {
				logf("第 %d 次尝试写入成功：etcd 已恢复", i+1)
				break
			}
		}
		time.Sleep(2500 * time.Millisecond)
		c.finish("重启前后各 1 次写入")
	}
}
