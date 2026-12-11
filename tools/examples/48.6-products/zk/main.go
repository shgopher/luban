package main

// 48.6 生产版（三）：真实 ZooKeeper 3.9.3 三节点。
//
// 两个场景：
//   -scenario=watch    一次性 watch vs 持久 watch：两次变更，各收到几条通知
//   -scenario=session  临时节点 + 会话超时：进程没了之后，多久从树上消失

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-zookeeper/zk"
)

var (
	servers  = flag.String("servers", "127.0.0.1:2181,127.0.0.1:2182,127.0.0.1:2183", "三个节点的地址")
	scenario = flag.String("scenario", "watch", "watch | session")
	readFrom = flag.String("read-from", "", "只连指定节点，默认连第一个")
	timeout  = flag.Int("timeout", 5, "会话超时秒数")
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%6dms] %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(format, a...))
}

func connect() *zk.Conn {
	addr := strings.Split(*servers, ",")
	if *readFrom != "" {
		addr = []string{*readFrom}
	}
	c, _, err := zk.Connect(addr, time.Duration(*timeout)*time.Second,
		zk.WithLogInfo(false))
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接失败：", err)
		os.Exit(1)
	}
	return c
}

func main() {
	flag.Parse()
	switch *scenario {
	case "watch":
		runWatch()
	case "session":
		runSession()
	case "poll":
		runPoll()
	default:
		fmt.Fprintln(os.Stderr, "未知场景：", *scenario)
		os.Exit(2)
	}
}

func runWatch() {
	c := connect()
	defer c.Close()
	const path = "/luban486/cfg"

	// 父节点先建好，否则 Create 会报 node does not exist。
	if _, err := c.Create("/luban486", nil, 0, zk.WorldACL(zk.PermAll)); err != nil && err != zk.ErrNodeExists {
		fmt.Fprintln(os.Stderr, "建父节点失败：", err)
		os.Exit(1)
	}
	_ = c.Delete(path, -1)

	_, err := c.Create(path, []byte("v1"), 0, zk.WorldACL(zk.PermAll))
	if err != nil {
		fmt.Fprintln(os.Stderr, "创建失败：", err)
		os.Exit(1)
	}
	logf("创建 %s = v1", path)

	// 一次性 watch：注册一次，只通知一次。
	_, _, ch, err := c.GetW(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logf("注册一次性 watch（GetW）")

	// 连续改两次，间隔 300ms。
	c.Set(path, []byte("v2"), -1)
	logf("第 1 次修改 → v2")
	select {
	case ev, ok := <-ch:
		if !ok {
			logf("通道已关闭（不该在这里出现）")
		} else {
			logf("收到事件 1：type=%s", ev.Type)
		}
	case <-time.After(3 * time.Second):
		logf("3s 内没收到事件 1")
	}
	c.Set(path, []byte("v3"), -1)
	logf("第 2 次修改 → v3")
	select {
	case ev, ok := <-ch:
		if !ok {
			logf("第 2 次变更后：watch 通道已被服务端关闭，收不到任何通知 —— 一次性 watch 已失效")
		} else {
			logf("收到事件 2：type=%s（不该发生）", ev.Type)
		}
	case <-time.After(3 * time.Second):
		logf("3s 内没有收到第 2 条通知 —— 一次性 watch 已失效，必须重新注册")
	}

	// 重新注册才能拿到第 3 次变更。
	_, _, ch2, _ := c.GetW(path)
	c.Set(path, []byte("v4"), -1)
	logf("重新注册 watch 后修改 → v4")
	select {
	case ev, ok := <-ch2:
		if ok {
			logf("重新注册后收到：type=%s", ev.Type)
		}
	case <-time.After(3 * time.Second):
		logf("重新注册后仍没收到")
	}

	// 持久 watch（3.6+ 的服务端能力）在 go-zookeeper v1.0.4 里还没有封装，
	// 这一段用 zkCli.sh 单独验证，见 README 与正文。
	logf("小结：一次性 watch 只通知 1 次；第 2 次变更必须重新注册才能拿到")
}

func runSession() {
	c := connect()
	defer c.Close()
	const path = "/luban486/workers/w1"

	for _, p := range []string{"/luban486", "/luban486/workers"} {
		if _, err := c.Create(p, nil, 0, zk.WorldACL(zk.PermAll)); err != nil && err != zk.ErrNodeExists {
			fmt.Fprintln(os.Stderr, "建父节点失败：", err)
			os.Exit(1)
		}
	}
	_ = c.Delete(path, -1)
	// 临时节点（ephemeral）：会话一断就消失，不需要别人清理。
	if _, err := c.Create(path, []byte("alive"), zk.FlagEphemeral, zk.WorldACL(zk.PermAll)); err != nil {
		fmt.Fprintln(os.Stderr, "创建失败：", err)
		os.Exit(1)
	}
	logf("创建临时节点 %s，会话超时设为 %ds", path, *timeout)
	logf("现在 kill 掉本进程（模拟 worker 崩溃），节点会在会话超时后消失")

	// 不调用 Close()，直接退出：和 kill -9 一样，TCP 连接断掉但会话还在服务端挂着，
	// 直到 sessionTimeout 到期才被清理。
	logf("进程立即退出（不 Close 会话），节点此时仍在树上")
	os.Exit(0)
}

// runPoll 从另一个会话观察临时节点什么时候消失。
func runPoll() {
	const path = "/luban486/workers/w1"
	st := time.Now()
	c := connect()
	defer c.Close()
	for {
		exists, _, err := c.Exists(path)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if !exists {
			logf("临时节点已消失：从本进程开始观察算起 %s（会话超时 %ds）",
				time.Since(st).Round(100*time.Millisecond), *timeout)
			return
		}
		if time.Since(st) > 40*time.Second {
			logf("等了 40s 节点还在，异常")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
