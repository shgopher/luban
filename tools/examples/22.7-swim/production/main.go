package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"github.com/hashicorp/memberlist"
)

type events struct {
	ch chan string
}

func (e *events) NotifyJoin(n *memberlist.Node) {
	e.ch <- fmt.Sprintf("join %s (%s:%d)", n.Name, n.Addr, n.Port)
}
func (e *events) NotifyLeave(n *memberlist.Node) {
	e.ch <- fmt.Sprintf("leave %s", n.Name)
}
func (e *events) NotifyUpdate(n *memberlist.Node) {}

func cfg(name string, port int, ev *events) *memberlist.Config {
	c := memberlist.DefaultLANConfig()
	c.Name = name
	c.BindAddr = "127.0.0.1"
	c.BindPort = port
	c.AdvertiseAddr = "127.0.0.1"
	c.AdvertisePort = port
	c.ProbeInterval = 100 * time.Millisecond
	c.ProbeTimeout = 60 * time.Millisecond
	c.SuspicionMaxTimeoutMult = 2
	c.GossipInterval = 50 * time.Millisecond
	c.PushPullInterval = 200 * time.Millisecond
	c.RetransmitMult = 2
	c.LogOutput = io.Discard
	if ev != nil {
		c.Events = ev
	}
	return c
}

func start(name string, port int, ev *events) (*memberlist.Memberlist, error) {
	return memberlist.Create(cfg(name, port, ev))
}

func waitMembers(ml *memberlist.Memberlist, want int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ml.NumMembers() == want {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func names(ml *memberlist.Memberlist) string {
	var xs []string
	for _, n := range ml.Members() {
		xs = append(xs, n.Name)
	}
	sort.Strings(xs)
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += ","
		}
		s += x
	}
	return s
}

func main() {
	scenario := flag.String("scenario", "crash", "crash | rejoin | bad-join | bad-bind")
	base := flag.Int("base-port", 17946, "起点端口，连续占用三个")
	flag.Parse()

	ev := &events{ch: make(chan string, 32)}
	drain := func() {
		for {
			select {
			case s := <-ev.ch:
				fmt.Println("event:", s)
			default:
				return
			}
		}
	}

	var nodes []*memberlist.Memberlist
	shutdownAll := func() {
		for _, n := range nodes {
			if n != nil {
				_ = n.Shutdown()
			}
		}
		fmt.Println("rollback: all nodes Shutdown()，无持久化文件、无残留监听")
	}

	a, err := start("A", *base, ev)
	if err != nil {
		fmt.Println("START-A-ERR:", err)
		os.Exit(2)
	}
	nodes = append(nodes, a)
	b, err := start("B", *base+1, nil)
	if err != nil {
		fmt.Println("START-B-ERR:", err)
		shutdownAll()
		os.Exit(2)
	}
	nodes = append(nodes, b)
	if _, err := b.Join([]string{fmt.Sprintf("127.0.0.1:%d", *base)}); err != nil {
		fmt.Println("JOIN-B-ERR:", err)
		shutdownAll()
		os.Exit(2)
	}

	// 失败路径 3：同一端口再绑一次，应当报 address already in use。
	if *scenario == "bad-bind" {
		_, err := start("X", *base, ev)
		fmt.Printf("bad-bind: second bind on %d -> cannot bind: %v\n", *base, err != nil)
		shutdownAll()
		return
	}

	// 失败路径 2：加入一个不可达地址，Join 超时并报错。
	if *scenario == "bad-join" {
		badCfg := cfg("Z", *base+9, ev)
		badCfg.ProbeInterval = 100 * time.Millisecond
		badCfg.Events = nil
		z, err := memberlist.Create(badCfg)
		if err == nil {
			_, jerr := z.Join([]string{"192.0.2.1:7946"})
			fmt.Printf("bad-join: unreachable peer -> error=%v\n", jerr != nil)
			_ = z.Shutdown()
		}
		shutdownAll()
		return
	}

	c, err := start("C", *base+2, nil)
	if err != nil {
		fmt.Println("START-C-ERR:", err)
		shutdownAll()
		os.Exit(2)
	}
	nodes = append(nodes, c)
	if _, err := c.Join([]string{fmt.Sprintf("127.0.0.1:%d", *base)}); err != nil {
		fmt.Println("JOIN-C-ERR:", err)
		shutdownAll()
		os.Exit(2)
	}
	ok := waitMembers(a, 3, 5*time.Second)
	// 等一小会收集 join 事件。
	time.Sleep(400 * time.Millisecond)
	drain()
	fmt.Printf("cluster: members=%d ok=%v names=%s\n", a.NumMembers(), ok, names(a))

	// 失败路径 1：C 崩溃（直接 Shutdown，不发 leave 广播，模拟进程消失）。
	_ = c.Shutdown()
	nodes[2] = nil
	fmt.Println("failure: shutdown C (simulate crash)")
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && a.NumMembers() != 2 {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	drain()
	fmt.Printf("after crash: members=%d names=%s\n", a.NumMembers(), names(a))

	if *scenario == "rejoin" {
		c2, err := start("C", *base+2, ev)
		if err != nil {
			fmt.Println("RESTART-C-ERR:", err)
			shutdownAll()
			os.Exit(2)
		}
		nodes[2] = c2
		_, err = c2.Join([]string{fmt.Sprintf("127.0.0.1:%d", *base)})
		ok2 := err == nil && waitMembers(a, 3, 5*time.Second)
		time.Sleep(300 * time.Millisecond)
		drain()
		fmt.Printf("rejoin: ok=%v members=%d names=%s\n", ok2, a.NumMembers(), names(a))
	}
	shutdownAll()
}
