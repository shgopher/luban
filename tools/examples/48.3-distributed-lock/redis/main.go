// 48.3 分布式锁 · 生产版：在真实 Redis 8.10 主从上演一遍三个失败路径
//
// 跑法（会自己拉起两个 redis-server，跑完清理）：
//
//	go run . -scenario all
//
// 场景：
//
//	s1  解锁不校验持有者：A 的 DEL 删掉了 B 的锁
//	s2  切主：旧主与新主各发一把锁，双持有；顺带测出 INCR 的 token 回退
//	s3  fencing：旧持有者的写被存储拒绝
//	s4  锁服务不可用：fail open 与 fail closed 的两种输出
//	s5  加锁 / 解锁延迟：p50 / p99
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

const (
	masterPort  = "6390"
	replicaPort = "6391"
)

type cluster struct {
	master, replica *redis.Client
	masterProc      *exec.Cmd
	replicaProc     *exec.Cmd
}

func startRedis(port string, extra ...string) (*exec.Cmd, error) {
	args := []string{"--port", port, "--save", "", "--appendonly", "no", "--logfile", "/tmp/rl-" + port + ".log"}
	args = append(args, extra...)
	cmd := exec.Command("redis-server", args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := redis.NewClient(&redis.Options{Addr: "127.0.0.1:" + port})
	for i := 0; i < 100; i++ {
		if c.Ping(ctx).Err() == nil {
			return cmd, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return cmd, fmt.Errorf("redis %s 没起来", port)
}

func startCluster() (*cluster, error) {
	mp, err := startRedis(masterPort, "--repl-diskless-sync-delay", "0")
	if err != nil {
		return nil, err
	}
	rp, err := startRedis(replicaPort, "--replicaof", "127.0.0.1", masterPort)
	if err != nil {
		return nil, err
	}
	c := &cluster{
		master:      redis.NewClient(&redis.Options{Addr: "127.0.0.1:" + masterPort}),
		replica:     redis.NewClient(&redis.Options{Addr: "127.0.0.1:" + replicaPort}),
		masterProc:  mp,
		replicaProc: rp,
	}
	// 等复制链路真的建起来，否则后面的时间线没有意义
	for i := 0; i < 500; i++ {
		info := c.replica.Info(ctx, "replication").Val()
		if strings.Contains(info, "master_link_status:up") {
			return c, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.stop()
	return nil, fmt.Errorf("主从链路没起来")
}

func (c *cluster) stop() {
	if c.masterProc != nil && c.masterProc.Process != nil {
		c.masterProc.Process.Kill()
	}
	if c.replicaProc != nil && c.replicaProc.Process != nil {
		c.replicaProc.Process.Kill()
	}
	exec.Command("redis-cli", "-p", masterPort, "shutdown", "nosave").Run()
	exec.Command("redis-cli", "-p", replicaPort, "shutdown", "nosave").Run()
}

// ---- 计时与打印 ----

var t0 = time.Now()

func logf(format string, args ...any) {
	fmt.Printf("[%5dms] %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(format, args...))
}

func sleep(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }

// ---- s1：解锁不校验持有者 ----

func s1(c *cluster) {
	fmt.Println("\n=== s1 解锁不校验持有者 ===")
	key := "lock:order:42"
	c.master.Del(ctx, key)

	logf("A 加锁：SET %s A-token NX PX 800", key)
	if c.master.SetNX(ctx, key, "A-token", 800*time.Millisecond).Val() {
		logf("  → OK，A 持锁（租约 0.8s）")
	}
	sleep(1000)
	logf("A 的业务还没跑完，租约已经过期（这就是 TTL 设短的代价）")
	logf("B 加锁：SET %s B-token NX PX 800", key)
	if c.master.SetNX(ctx, key, "B-token", 800*time.Millisecond).Val() {
		logf("  → OK，B 现在持锁")
	}
	logf("A 跑完了，用它记忆里的键名解锁：DEL %s", key)
	c.master.Del(ctx, key)
	logf("  → 删掉的是 B 的锁（DEL 不看 value）")
	logf("C 加锁：")
	if c.master.SetNX(ctx, key, "C-token", 30*time.Second).Val() {
		logf("  → OK，C 也进了临界区，此刻 B 和 C 都以为自己独占")
	}

	// 正确写法：GET + DEL 用 Lua 绑定成一个原子动作
	logf("换成 Lua 解锁：A 的 token 与当前 value 不符 → 返回 0，不删")
	unlock := redis.NewScript(`if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end`)
	logf("  A 解锁返回 %v（B/C 的锁被保住）", unlock.Run(ctx, c.master, []string{key}, "A-token").Val())
	logf("  C 自己解锁返回 %v", unlock.Run(ctx, c.master, []string{key}, "C-token").Val())
	logf("  当前 %s = %q", key, c.master.Get(ctx, key).Val())
}

// ---- s2：切主，双持有 ----

func s2(c *cluster) {
	fmt.Println("\n=== s2 切主：旧主与新主各发一把锁 ===")
	key, seqKey := "lock:sku:42", "seq:sku:42"
	c.master.Del(ctx, key, seqKey)

	logf("复制链路 up，从库 offset = %s", offsetOf(c.replica))
	logf("切主第一步：把从库提升为新主 —— 从这一毫秒起，两个节点各说各话")
	if err := c.replica.Do(ctx, "REPLICAOF", "NO", "ONE").Err(); err != nil {
		logf("  提升失败：%v", err)
		return
	}
	logf("  新主 role = %s", roleOf(c.replica))

	tokA := c.master.Incr(ctx, seqKey).Val()
	okA := c.master.SetNX(ctx, key, "A", 60*time.Second).Val()
	logf("切主第二步：A 仍在旧主上加锁（分区里旧主不知道自己已经不是主）：token=%d，SET NX → %v", tokA, okA)
	logf("  旧主 GET %s = %q；新主 GET %s = %q", key, c.master.Get(ctx, key).Val(), key, c.replica.Get(ctx, key).Val())

	tokB := c.replica.Incr(ctx, seqKey).Val()
	okB := c.replica.SetNX(ctx, key, "B", 60*time.Second).Val()
	logf("B 在新主上加锁：INCR %s → token=%d，SET NX → %v", seqKey, tokB, okB)
	logf("  旧主 GET = %q；新主 GET = %q —— 双持有，而且两边都没收到任何通知",
		c.master.Get(ctx, key).Val(), c.replica.Get(ctx, key).Val())
	logf("顺带测到一个更糟的事：两个「锁服务」发出的 token 都是 %d —— INCR 跟着回退的数据一起回退了", tokA)
}

func offsetOf(r *redis.Client) string {
	for _, line := range strings.Split(r.Info(ctx, "replication").Val(), "\n") {
		if strings.HasPrefix(line, "slave_repl_offset:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "slave_repl_offset:"))
		}
	}
	return "?"
}

func roleOf(r *redis.Client) string {
	for _, line := range strings.Split(r.Info(ctx, "replication").Val(), "\n") {
		if strings.HasPrefix(line, "role:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "role:"))
		}
	}
	return "?"
}

// ---- s3：fencing 把双写变成显式失败 ----

const fenceScript = `
local last = tonumber(redis.call('GET', KEYS[2]) or '0')
local tok  = tonumber(ARGV[1])
if tok <= last then return -1 end          -- 旧持有者：拒绝
redis.call('SET', KEYS[2], tok)            -- 记住见过的最大 token
return redis.call('DECRBY', KEYS[1], ARGV[2])`

func s3(c *cluster) {
	fmt.Println("\n=== s3 fencing：存储校验单调 token ===")
	stock, fence := "stock:sku:42", "fence:sku:42"
	// 在「当前活着的这一边」上准备库存，并把 fence 清成 0
	live := c.replica
	live.Del(ctx, fence)
	live.Set(ctx, stock, 100, 0)
	w := redis.NewScript(fenceScript)

	logf("库存 %s = %v，fence 已清零（等价于新主上的全新存储）", stock, live.Get(ctx, stock).Val())
	logf("这里把 token 固定成 2 和 1 两个不同的值：s2 里两个主各发了同一个 1，fence 反而会误伤")
	logf("B（token=2）扣一件：返回 %v", w.Run(ctx, live, []string{stock, fence}, 2, 1).Val())
	logf("A（token=1）醒来，也扣一件：返回 %v（-1 = 被拒绝）", w.Run(ctx, live, []string{stock, fence}, 1, 1).Val())
	logf("  库存 = %v，fence = %v：A 的写变成了一次显式失败，而不是静默覆盖",
		live.Get(ctx, stock).Val(), live.Get(ctx, fence).Val())

	// 反过来的顺序：fencing 拦不住「先落地、后被覆盖」
	live.Del(ctx, fence)
	live.Set(ctx, stock, "100", 0)
	store := func(tok int64, v string) int64 {
		s := redis.NewScript(`local last = tonumber(redis.call('GET', KEYS[2]) or '0')
if tonumber(ARGV[1]) <= last then return 0 end
redis.call('SET', KEYS[2], ARGV[1])
return redis.call('SET', KEYS[1], ARGV[2]) and 1 or 0`)
		return s.Run(ctx, live, []string{stock, fence}, tok, v).Val().(int64)
	}
	logf("若业务写的是「置为某值」而不是「减一」：A（token=1）先写 99 → %v", store(1, "99"))
	logf("  B（token=2）后写 99 → %v（两次都成功，A 那次被覆盖，fencing 管不了）", store(2, "99"))
}

// ---- s4：锁服务不可用，fail open / fail closed ----

func s4(c *cluster) {
	fmt.Println("\n=== s4 锁服务不可用：两种决策，两种后果 ===")
	c.stop()
	c.masterProc, c.replicaProc = nil, nil
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:" + masterPort,
		DialTimeout: 300 * time.Millisecond, MaxRetries: 0})
	defer down.Close()

	err := down.SetNX(ctx, "lock:order:7", "A", 10*time.Second).Err()
	logf("加锁请求失败：%v", truncate(err, 60))
	logf("fail open ：跳过锁直接扣库存 → 分区期间所有实例都在扣（互斥彻底失效）")
	logf("fail closed：返回 503 让上游重试 → 这段时间这批请求全部失败，但没人双写")
	logf("资金 / 库存这类场景选后者；「避免重复跑批」这类效率锁可以选前者")
}

func truncate(err error, n int) string {
	if err == nil {
		return "nil"
	}
	s := err.Error()
	if len(s) > n {
		s = s[:n] + "..."
	}
	return s
}

// ---- s5：延迟 ----

func s5(c *cluster) {
	fmt.Println("\n=== s5 单实例加锁 / 解锁延迟（各 2000 次） ===")
	key := "lock:perf"
	unlock := redis.NewScript(`if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end`)
	lockSamples := make([]time.Duration, 0, 2000)
	unlockSamples := make([]time.Duration, 0, 2000)
	for i := 0; i < 2000; i++ {
		t := time.Now()
		c.master.SetNX(ctx, key, "p", 5*time.Second)
		lockSamples = append(lockSamples, time.Since(t))
		t = time.Now()
		unlock.Run(ctx, c.master, []string{key}, "p")
		unlockSamples = append(unlockSamples, time.Since(t))
	}
	p := func(name string, s []time.Duration) {
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		var sum time.Duration
		for _, d := range s {
			sum += d
		}
		logf("%s：均值 %dµs，p50 %dµs，p99 %dµs",
			name, sum.Microseconds()/int64(len(s)), s[len(s)/2].Microseconds(), s[len(s)*99/100].Microseconds())
	}
	p("SET NX PX", lockSamples)
	p("Lua 解锁 ", unlockSamples)
	logf("这是 loopback，同机同进程；跨机房时加锁的下界是 1 个 RTT（北京–上海约 30ms）")
}

func main() {
	scenario := flag.String("scenario", "all", "all|s1|s2|s3|s4|s5")
	flag.Parse()

	c, err := startCluster()
	if err != nil {
		fmt.Println("启动 Redis 主从失败：", err)
		os.Exit(1)
	}
	fmt.Printf("Redis %s + replica %s，主从已同步\n", versionOf(c.master), replicaPort)

	run := map[string]func(*cluster){"s1": s1, "s2": s2, "s3": s3, "s4": s4, "s5": s5}
	order := []string{"s1", "s2", "s3", "s5", "s4"}
	if *scenario != "all" {
		order = []string{*scenario}
	}
	for _, name := range order {
		if fn, ok := run[name]; ok {
			fn(c)
		}
	}
	c.stop()
	fmt.Println("\n清理完成：两个 redis-server 已关闭")
}

func versionOf(r *redis.Client) string {
	for _, line := range strings.Split(r.Info(ctx, "server").Val(), "\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	return "?"
}
