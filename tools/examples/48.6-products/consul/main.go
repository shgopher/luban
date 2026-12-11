package main

// 48.6 生产版（二）：真实 Consul 1.20 三节点。
//
// 三个场景：
//   -scenario=stale     KV 读：默认模式与 ?consistent 在 follower 上的差别
//   -scenario=blocking  blocking query：带 index 的长轮询，变更才返回（没有服务端推送）
//   -scenario=ttl       TTL 健康检查：停止心跳后，多久变 critical、多久被摘除

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/consul/api"
)

var (
	addrs    = flag.String("addrs", "127.0.0.1:8500,127.0.0.1:8600,127.0.0.1:8700", "三个 server 的 HTTP 地址")
	scenario = flag.String("scenario", "blocking", "stale | blocking | ttl")
	reads    = flag.Int("reads", 300, "stale 场景每种模式读多少次")
	readFrom = flag.String("read-from", "", "stale 场景从哪个地址读，默认自动挑一个 follower")
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%6dms] %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(format, a...))
}

func newClient(addr string) *api.Client {
	cfg := api.DefaultConfig()
	cfg.Address = addr
	c, err := api.NewClient(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return c
}

func main() {
	flag.Parse()
	list := splitAddrs(*addrs)
	switch *scenario {
	case "stale":
		runStale(list)
	case "blocking":
		runBlocking(list)
	case "ttl":
		runTTL(list)
	default:
		fmt.Fprintln(os.Stderr, "未知场景：", *scenario)
		os.Exit(2)
	}
}

func splitAddrs(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// leaderAddr 找出 leader 和任意一个 follower 的 HTTP 地址。
// 做法：/v1/status/leader 给出 leader 的 raft 地址（IP:8300），
// 再用 /v1/agent/members 把这个 IP 换回节点名，最后按命名规则换回本地端口。
func leaderAddr(list []string) (leader, follower string) {
	c := newClient(list[0])
	raftLeader, err := c.Status().Leader()
	if err != nil || raftLeader == "" {
		return list[0], list[1]
	}
	members, err := c.Agent().Members(false)
	if err != nil {
		return list[0], list[1]
	}
	leaderIP := raftLeader
	for i := len(raftLeader) - 1; i >= 0; i-- {
		if raftLeader[i] == ':' {
			leaderIP = raftLeader[:i]
			break
		}
	}
	leaderName := ""
	for _, m := range members {
		if m.Addr == leaderIP {
			leaderName = m.Name
		}
	}
	// 节点名形如 consul486-2，对应本地端口 8600。
	for _, a := range list {
		if portOf(leaderName) != "" && a == "127.0.0.1:"+portOf(leaderName) {
			leader = a
		}
	}
	if leader == "" {
		return list[0], list[1]
	}
	for _, a := range list {
		if a != leader {
			follower = a
			return
		}
	}
	return
}

func portOf(name string) string {
	const prefix = "consul486-"
	if len(name) <= len(prefix) || name[:len(prefix)] != prefix {
		return ""
	}
	n := 0
	for _, r := range name[len(prefix):] {
		if r < '0' || r > '9' {
			return ""
		}
		n = n*10 + int(r-'0')
	}
	return strconv.Itoa(8500 + (n-1)*100)
}

func runStale(list []string) {
	leader, follower := leaderAddr(list)
	if *readFrom != "" {
		follower = *readFrom
	}
	logf("leader=%s  follower=%s（读都打在 follower 上）", leader, follower)

	w := newClient(leader)
	r := newClient(follower)
	const key = "luban486/seq"

	// 从现有值接着写
	var start int64
	if p, _, err := w.KV().Get(key, nil); err == nil && p != nil {
		start, _ = strconv.ParseInt(string(p.Value), 10, 64)
	}
	logf("写端从 %d 接着往上写", start+1)

	var committed atomic.Int64
	committed.Store(start)
	var written atomic.Int64
	var stop atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := start + 1; !stop.Load(); i++ {
			if _, err := w.KV().Put(&api.KVPair{Key: key, Value: []byte(strconv.FormatInt(i, 10))}, nil); err != nil {
				continue
			}
			committed.Store(i)
			written.Add(1)
		}
	}()
	time.Sleep(500 * time.Millisecond)

	type row struct {
		name           string
		stale          int
		p50, p99       time.Duration
		lastContactDur time.Duration
		note           string
	}
	var rows []row
	for _, mode := range []struct {
		name string
		opt  *api.QueryOptions
		note string
	}{
		{"default", &api.QueryOptions{}, "不加参数：Consul 允许 follower 直接回答"},
		{"consistent", &api.QueryOptions{RequireConsistent: true}, "?consistent：强制走 leader"},
	} {
		lat := make([]time.Duration, 0, *reads)
		stale := 0
		var lastContact time.Duration
		for i := 0; i < *reads; i++ {
			target := committed.Load()
			st := time.Now()
			opt := *mode.opt
			p, meta, err := r.KV().Get(key, &opt)
			lat = append(lat, time.Since(st))
			if err != nil || p == nil {
				continue
			}
			lastContact = meta.LastContact
			v, _ := strconv.ParseInt(string(p.Value), 10, 64)
			if v < target {
				stale++
			}
		}
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		rows = append(rows, row{mode.name, stale, lat[len(lat)/2], lat[len(lat)*99/100], lastContact, mode.note})
	}
	stop.Store(true)
	wg.Wait()

	fmt.Println()
	fmt.Printf("%-11s %7s %7s %8s %9s %9s %12s  %s\n", "读模式", "读次数", "陈旧读", "陈旧率", "p50", "p99", "LastContact", "说明")
	fmt.Println("-------------------------------------------------------------------------------------------------------------")
	for _, r := range rows {
		fmt.Printf("%-11s %7d %7d %7.2f%% %9s %9s %12s  %s\n", r.name, *reads, r.stale,
			float64(r.stale)/float64(*reads)*100, r.p50.Round(time.Microsecond),
			r.p99.Round(time.Microsecond), r.lastContactDur.Round(time.Millisecond).String(), r.note)
	}
	fmt.Println()
	logf("写端一共写了 %d 条，速率约 %.0f 次/秒", written.Load(), float64(written.Load())/time.Since(t0).Seconds())
}

func runBlocking(list []string) {
	leader, _ := leaderAddr(list)
	c := newClient(leader)
	const key = "luban486/config/route"

	c.KV().Put(&api.KVPair{Key: key, Value: []byte("v1")}, nil)
	p, meta, _ := c.KV().Get(key, nil)
	logf("初始值 %s，当前 X-Consul-Index=%d", p.Value, meta.LastIndex)

	// 1 秒后在另一个 goroutine 里改值，主协程用 blocking query 挂着。
	go func() {
		time.Sleep(1 * time.Second)
		c.KV().Put(&api.KVPair{Key: key, Value: []byte("v2")}, nil)
		logf("写端把值改成 v2")
	}()

	st := time.Now()
	opt := &api.QueryOptions{WaitIndex: meta.LastIndex, WaitTime: 15 * time.Second}
	p2, meta2, err := c.KV().Get(key, opt)
	if err != nil {
		logf("blocking query 出错：%v", err)
		return
	}
	logf("blocking query 返回：值=%s，耗时 %s，新 index=%d（旧 index=%d）",
		p2.Value, time.Since(st).Round(time.Millisecond), meta2.LastIndex, meta.LastIndex)

	// 没有变更时，它会把连接挂满 WaitTime 才返回。
	st = time.Now()
	opt2 := &api.QueryOptions{WaitIndex: meta2.LastIndex, WaitTime: 3 * time.Second}
	_, meta3, err := c.KV().Get(key, opt2)
	if err != nil {
		logf("第二次 blocking query 出错：%v", err)
		return
	}
	logf("没有变更时：挂满 wait=%s 才返回，index 不变（%d），耗时 %s",
		"3s", meta3.LastIndex, time.Since(st).Round(time.Millisecond))
	logf("结论：Consul 没有服务端推送，所谓 watch 就是「带 index 的长轮询」；每个 watch 占一条连接")
}

func runTTL(list []string) {
	leader, _ := leaderAddr(list)
	c := newClient(leader)

	const id = "luban486-web-1"
	const checkID = "luban486-web-1-ttl"
	c.Agent().ServiceDeregister(id)

	// TTL 最小 10s；DeregisterCriticalServiceAfter 是「critical 之后多久自动摘除」。
	reg := &api.AgentServiceRegistration{
		ID:      id,
		Name:    "web",
		Port:    8080,
		Address: "10.0.1.21",
		Check: &api.AgentServiceCheck{
			CheckID:                        checkID,
			TTL:                            "10s",
			DeregisterCriticalServiceAfter: "1m",
			Status:                         "passing",
		},
	}
	if err := c.Agent().ServiceRegister(reg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logf("注册服务 %s，TTL=10s，DeregisterCriticalServiceAfter=1m", id)

	for i := 1; i <= 2; i++ {
		time.Sleep(2 * time.Second)
		if err := c.Agent().UpdateTTL(checkID, "ok", api.HealthPassing); err != nil {
			logf("第 %d 次心跳失败：%v", i, err)
		} else {
			logf("第 %d 次心跳成功（TTL 重置为 10s）", i)
		}
	}

	stopAt := time.Now()
	logf("停止心跳，开始轮询健康状态")

	var criticalAt, goneAt time.Duration
	for {
		el := time.Since(stopAt)
		h, _, err := c.Health().Checks("web", nil)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		status, exists := "gone", false
		for _, ck := range h {
			if ck.CheckID == checkID {
				status, exists = ck.Status, true
			}
		}
		if !exists {
			if goneAt == 0 {
				goneAt = el
				logf("服务已被摘除（停止心跳后 %s）", el.Round(100*time.Millisecond))
			}
			break
		}
		if status == api.HealthCritical && criticalAt == 0 {
			criticalAt = el
			logf("状态变为 critical（停止心跳后 %s）", el.Round(100*time.Millisecond))
		}
		if el > 150*time.Second {
			logf("等了 150s 仍未摘除，异常")
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	logf("小结：critical 用了 %s（TTL=10s），摘除用了 %s（critical 后再等 1m）",
		criticalAt.Round(100*time.Millisecond), goneAt.Round(100*time.Millisecond))
	c.Agent().ServiceDeregister(id)
}
