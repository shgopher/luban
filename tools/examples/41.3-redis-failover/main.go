// 41.3 的「Redis 主从切换」实测：主库被 kill 之后，读请求有多久拿不到缓存。
//
// 跑在 docker 网络里（见 docker-compose.yml 的 app 服务），两个客户端同时压测：
//
//	A 写死主库地址 master:6379 —— 不知道有从库、也不知道有哨兵
//	B 走哨兵（go-redis NewFailoverClient）—— 订阅 +switch-master，主库换了自动跟过去
//
// 宿主机脚本 run.sh 会在预热结束后执行 docker kill f413-master，
// 并把 kill 的时刻写进 killed_at（epoch 毫秒），程序读它来对齐时间轴。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var start = time.Now()

func rel(t time.Time) time.Duration { return t.Sub(start) }

func sec(d time.Duration) string { return fmt.Sprintf("%.2fs", d.Seconds()) }

type sample struct {
	t   time.Duration
	ok  bool
	err string
}

type probe struct {
	name string
	desc string
	cli  *redis.Client
	mu   sync.Mutex
	recs []sample
}

func (p *probe) run(ctx context.Context, rate, keys int) {
	tk := time.NewTicker(time.Second / time.Duration(rate))
	defer tk.Stop()
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			id := i%keys + 1
			c, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
			t0 := time.Now()
			err := p.cli.Get(c, "product:"+strconv.Itoa(id)).Err()
			cancel()
			s := sample{t: rel(t0), ok: err == nil}
			if err != nil {
				s.err = shortErr(err)
			}
			p.mu.Lock()
			p.recs = append(p.recs, s)
			p.mu.Unlock()
		}
	}
}

func shortErr(err error) string {
	s := err.Error()
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 96 {
		s = s[:96] + "…"
	}
	return s
}

// report 打印一个客户端的时间线。tKill 是主库被 kill 的相对时刻（<0 表示没读到）。
func (p *probe) report(tKill, end time.Duration, prodQPS, limitQPS int) {
	p.mu.Lock()
	recs := append([]sample(nil), p.recs...)
	p.mu.Unlock()

	var okN, failN int
	var firstFail, lastFail time.Duration = -1, -1
	var firstErr, lastErr string
	errCount := map[string]int{}
	for _, s := range recs {
		if s.ok {
			okN++
			continue
		}
		failN++
		errCount[s.err]++
		if firstFail < 0 {
			firstFail = s.t
			firstErr = s.err
		}
		lastFail = s.t
		lastErr = s.err
	}

	fmt.Printf("\n── 客户端 %s（%s）\n", p.name, p.desc)
	fmt.Printf("   请求 %d 个：成功 %d，失败 %d\n", len(recs), okN, failN)
	if failN == 0 {
		fmt.Printf("   全程没有失败请求\n")
		return
	}
	fmt.Printf("   第一个失败在 t=%s，最后一个失败在 t=%s\n", sec(firstFail), sec(lastFail))
	fmt.Printf("   第一条错误：%s\n", firstErr)
	if lastErr != firstErr {
		fmt.Printf("   最后一条错误：%s\n", lastErr)
	}
	fmt.Printf("   错误分布：%s\n", topErrs(errCount, 3))
	fmt.Printf("   每秒失败数（前 40 秒）：%s\n", failHistogram(recs, 40))

	if tKill < 0 {
		fmt.Printf("   （没读到 killed_at，按第一个失败 t=%s 当作起点）\n", sec(firstFail))
		tKill = firstFail
	}

	// 恢复时刻 = 最后一个失败；它之后还有成功请求，才算真的恢复了
	var firstOKAfterLastFail time.Duration = -1
	for _, s := range recs {
		if s.ok && s.t > lastFail {
			firstOKAfterLastFail = s.t
			break
		}
	}

	if firstOKAfterLastFail < 0 {
		window := end - tKill
		fmt.Printf("   不可用窗口：t=%s → 实验结束（t=%s），共 %s，**一直没恢复**\n",
			sec(tKill), sec(end), sec(window))
		fmt.Printf("   折算：读 QPS %d 全放行 → %.0f 次回源；限流 %d QPS → %.0f 次落到库，剩下 %.0f 次被拒\n",
			prodQPS, window.Seconds()*float64(prodQPS),
			limitQPS, window.Seconds()*float64(limitQPS),
			window.Seconds()*float64(prodQPS-limitQPS))
		return
	}

	window := lastFail - tKill
	fmt.Printf("   不可用窗口：t=%s（kill）→ t=%s（最后一个失败），共 %s；t=%s 起恢复成功\n",
		sec(tKill), sec(lastFail), sec(window), sec(firstOKAfterLastFail))
	fmt.Printf("   窗口内失败 %d 次（按 %d QPS 折算，生产上这段时间回源 %.0f 次）\n",
		failN, prodQPS, window.Seconds()*float64(prodQPS))
	fmt.Printf("   折算：全放行 → %.0f 次回源；限流 %d QPS → %.0f 次落到库，剩下 %.0f 次被拒\n",
		window.Seconds()*float64(prodQPS),
		limitQPS, window.Seconds()*float64(limitQPS),
		window.Seconds()*float64(prodQPS-limitQPS))
}

// topErrs 取出现最多的几条错误。
func topErrs(m map[string]int, n int) string {
	type kv struct {
		k string
		v int
	}
	var all []kv
	for k, v := range m {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v })
	if len(all) > n {
		all = all[:n]
	}
	parts := make([]string, 0, len(all))
	for _, e := range all {
		parts = append(parts, fmt.Sprintf("%d× %s", e.v, e.k))
	}
	return strings.Join(parts, "；")
}

// failHistogram 按秒统计失败数，只列有失败的秒。
func failHistogram(recs []sample, secs int) string {
	buckets := make([]int, secs)
	for _, s := range recs {
		if s.ok {
			continue
		}
		i := int(s.t.Seconds())
		if i >= 0 && i < secs {
			buckets[i]++
		}
	}
	var parts []string
	for i, n := range buckets {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%ds:%d", i, n))
		}
	}
	if len(parts) == 0 {
		return "（无）"
	}
	return strings.Join(parts, " ")
}

func main() {
	dur := flag.Duration("dur", 60*time.Second, "压测总时长")
	warm := flag.Duration("warm", 3*time.Second, "就绪后等多久再由宿主机 kill 主库（仅用于打印）")
	rate := flag.Int("rate", 500, "每个客户端每秒读多少次")
	keys := flag.Int("keys", 1000, "预置多少个 key")
	prodQPS := flag.Int("prod-qps", 30000, "折算用的生产读 QPS")
	limitQPS := flag.Int("limit-qps", 500, "折算用的回源限流上限")
	flag.Parse()

	ctx := context.Background()

	// 客户端 A：写死主库地址
	pinned := redis.NewClient(&redis.Options{
		Addr:        "master:6379",
		DialTimeout: 200 * time.Millisecond, ReadTimeout: 200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond, MaxRetries: 1, PoolSize: 8,
	})
	defer pinned.Close()

	// 客户端 B：走哨兵
	viaSentinel := redis.NewFailoverClient(&redis.FailoverOptions{
		MasterName:    "mymaster",
		SentinelAddrs: []string{"sentinel1:26379", "sentinel2:26379", "sentinel3:26379"},
		DialTimeout:   200 * time.Millisecond, ReadTimeout: 200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond, MaxRetries: 1, PoolSize: 8,
	})
	defer viaSentinel.Close()

	// ── 预置数据 ─────────────────────────────────────────────
	for i := 1; i <= *keys; i++ {
		if err := pinned.Set(ctx, "product:"+strconv.Itoa(i), "v"+strconv.Itoa(i), 0).Err(); err != nil {
			fmt.Println("预置数据失败：", err)
			os.Exit(1)
		}
	}
	time.Sleep(1500 * time.Millisecond) // 等复制过去

	// 切换前哨兵眼里的拓扑
	sc := redis.NewSentinelClient(&redis.Options{Addr: "sentinel1:26379"})
	defer sc.Close()
	before, _ := sc.GetMasterAddrByName(ctx, "mymaster").Result()
	reps, _ := sc.Replicas(ctx, "mymaster").Result()

	// 两个客户端各读一遍，确认都能读到
	hitA, hitB := 0, 0
	for i := 1; i <= *keys; i++ {
		k := "product:" + strconv.Itoa(i)
		if v, err := pinned.Get(ctx, k).Result(); err == nil && v != "" {
			hitA++
		}
		if v, err := viaSentinel.Get(ctx, k).Result(); err == nil && v != "" {
			hitB++
		}
	}

	fmt.Println("=== 实验条件 ===")
	fmt.Printf("拓扑：1 主（master:6379）+ %d 从 + 3 哨兵（quorum 2）\n", len(reps))
	fmt.Printf("哨兵参数：down-after-milliseconds=%s，failover-timeout=%s\n",
		sentinelConf(ctx, sc, "down-after-milliseconds"),
		sentinelConf(ctx, sc, "failover-timeout"))
	fmt.Printf("数据：%d 个 key（product:1..%d），切换前 A 读到 %d 个、B 读到 %d 个\n",
		*keys, *keys, hitA, hitB)
	fmt.Printf("压测：两个客户端各 %d QPS，持续 %s；超时 200ms，MaxRetries=1\n", *rate, dur.String())
	fmt.Printf("折算口径：生产读 QPS %d，回源限流 %d QPS\n", *prodQPS, *limitQPS)
	fmt.Printf("哨兵认为的主库（切换前）：%s\n", strings.Join(before, ":"))

	// ── 开始压测 ─────────────────────────────────────────────
	runCtx, stop := context.WithTimeout(ctx, *dur)
	defer stop()

	pa := &probe{name: "A", desc: "写死主库地址 master:6379", cli: pinned}
	pb := &probe{name: "B", desc: "走哨兵 mymaster（go-redis NewFailoverClient）", cli: viaSentinel}
	var wg sync.WaitGroup
	for _, p := range []*probe{pa, pb} {
		wg.Add(1)
		go func(p *probe) { defer wg.Done(); p.run(runCtx, *rate, *keys) }(p)
	}

	// 通知宿主机：可以 kill 了
	_ = os.WriteFile("/work/ready", []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 0o644)
	fmt.Printf("\n[ready] t=%s，等待宿主机 kill 主库（约 %s 后）\n", sec(rel(time.Now())), warm.String())

	// 盯 killed_at
	var tKill time.Duration = -1
	for runCtx.Err() == nil {
		if b, err := os.ReadFile("/work/killed_at"); err == nil {
			if ms, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil {
				tKill = time.Duration(ms-start.UnixMilli()) * time.Millisecond
				fmt.Printf("[kill] 主库在 t=%s 被 kill（killed_at=%d）\n", sec(tKill), ms)
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}

	wg.Wait()
	end := rel(time.Now())

	// ── 切换后的状态 ─────────────────────────────────────────
	after, _ := sc.GetMasterAddrByName(ctx, "mymaster").Result()
	fmt.Println("\n=== 切换结果 ===")
	fmt.Printf("哨兵认为的主库（切换后）：%s\n", strings.Join(after, ":"))
	if strings.Join(before, ":") == strings.Join(after, ":") {
		fmt.Println("（没变——切换没发生）")
	}

	pa.report(tKill, end, *prodQPS, *limitQPS)
	pb.report(tKill, end, *prodQPS, *limitQPS)

	// 数据完整性：切换后 B 能读到多少
	hit, miss := 0, 0
	for i := 1; i <= *keys; i++ {
		if v, err := viaSentinel.Get(ctx, "product:"+strconv.Itoa(i)).Result(); err == nil && v != "" {
			hit++
		} else {
			miss++
		}
	}
	size, _ := viaSentinel.DBSize(ctx).Result()
	fmt.Println("\n=== 数据完整性（切换后，用客户端 B 读） ===")
	fmt.Printf("DBSIZE=%d，%d 个 key 里读到 %d 个、丢 %d 个\n", size, *keys, hit, miss)

	fmt.Printf("\n[done] 实验在 t=%s 结束\n", sec(end))
}

// sentinelConf 从 SENTINEL masters 的回复里取一项配置。
func sentinelConf(ctx context.Context, sc *redis.SentinelClient, key string) string {
	res, err := sc.Masters(ctx).Result()
	if err != nil || len(res) == 0 {
		return "?"
	}
	switch m := res[0].(type) {
	case map[interface{}]interface{}:
		if v, ok := m[key]; ok {
			return fmt.Sprint(v)
		}
	case map[string]interface{}:
		if v, ok := m[key]; ok {
			return fmt.Sprint(v)
		}
	}
	return "?"
}
