// 41.6 生产版：Redis Cluster 热点 key 与分片实测
//
// 前置：Docker 专用网络 hotkeynet（172.30.0.0/24）里 6 个 Redis 节点
// 组成 3 主 3 从集群（172.30.0.10-15:7000），起法见 README.md。
// 本程序编译成静态二进制后在该网络内的容器里运行（见 README）。
// 所有实验围绕同一个热点商品 key「product:42」。
//
//   slot      单个 key 只落一个槽：直连别的节点写它会被 MOVED 重定向
//   spread    热点 key 打散：product:42:r0..r15（无花括号）散到不同槽/主节点
//   sametag   反面教材：花括号 Hash Tag 把 16 个分片 key 全聚到一个槽
//   fanout    写放大/读聚合实测：写 1 个 key vs 写 16 个分片（pipeline）
//   lag       主库写 → 从库可见的复制延迟实测（10 轮）
//   readonly  副本直读：不开 READONLY 报 MOVED，开了才返回数据
package main

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

var addrs = []string{
	"172.30.0.10:7000", "172.30.0.11:7000", "172.30.0.12:7000",
	"172.30.0.13:7000", "172.30.0.14:7000", "172.30.0.15:7000",
}

func newCluster() *redis.ClusterClient {
	return redis.NewClusterClient(&redis.ClusterOptions{Addrs: addrs})
}

// slotOwners 返回 槽号 → 负责该槽的主节点地址
func slotOwners(c *redis.ClusterClient) map[int]string {
	m := map[int]string{}
	slots, err := c.ClusterSlots(ctx).Result()
	if err != nil {
		panic(err)
	}
	for _, s := range slots {
		if len(s.Nodes) > 0 {
			for i := s.Start; i <= s.End; i++ {
				m[i] = strings.Split(s.Nodes[0].Addr, "@")[0]
			}
		}
	}
	return m
}

// replicaOf 找出 owner 主节点的第一个副本地址（解析 CLUSTER NODES）
func replicaOf(c *redis.ClusterClient, owner string) string {
	nodes, err := c.ClusterNodes(ctx).Result()
	if err != nil {
		panic(err)
	}
	var masterID string
	for _, line := range strings.Split(nodes, "\n") {
		f := strings.Fields(line)
		if len(f) > 3 && strings.Split(f[1], "@")[0] == owner {
			masterID = f[0]
		}
	}
	for _, line := range strings.Split(nodes, "\n") {
		f := strings.Fields(line)
		// 副本行没有槽位段，只有 8 个字段，判据用 > 3
		if len(f) > 3 && f[3] == masterID && strings.Contains(f[2], "slave") {
			return strings.Split(f[1], "@")[0]
		}
	}
	return ""
}

func main() {
	scenario := flag.String("scenario", "all", "slot|tag|wrongtag|fanout|lag|readonly|all")
	flag.Parse()
	c := newCluster()
	defer c.Close()
	owners := slotOwners(c)

	run := func(name string, f func()) {
		if *scenario == "all" || *scenario == name {
			fmt.Printf("\n== %s ==\n", name)
			f()
		}
	}

	// ① 单个 key 只落一个槽：谁拥有它，谁就吃下它全部的 QPS
	run("slot", func() {
		key := "product:42"
		slot, _ := c.ClusterKeySlot(ctx, key).Result()
		fmt.Printf("key %q → 槽 %d → 主节点 %s\n", key, slot, owners[int(slot)])
		// 不带重定向能力直连别的节点写它：被 MOVED 打回
		raw := redis.NewClient(&redis.Options{Addr: "172.30.0.10:7000"})
		defer raw.Close()
		err := raw.Set(ctx, key, "v", 0).Err()
		fmt.Printf("直连 172.30.0.10 写它（集群客户端会自动跟进，裸客户端不会）→ %v\n", err)
	})

	// ② 热点 key 打散：加后缀让每个 key 独立哈希，散到不同槽/主节点
	run("spread", func() {
		cnt := map[string]int{}
		for i := 0; i < 16; i++ {
			// 注意：后缀不能包进花括号。花括号里的内容是 Hash Tag，
			// 同 tag 的 key 会被强制聚到同一个槽（见 sametag 实验）
			key := fmt.Sprintf("product:42:r%d", i)
			slot, _ := c.ClusterKeySlot(ctx, key).Result()
			node := owners[int(slot)]
			cnt[node]++
			fmt.Printf("  %-15s 槽 %-5d → %s\n", key, slot, node)
		}
		var nodes []string
		for n := range cnt {
			nodes = append(nodes, n)
		}
		sort.Strings(nodes)
		fmt.Println("分布汇总：")
		for _, n := range nodes {
			fmt.Printf("  %s ← %d 个分片\n", n, cnt[n])
		}
	})

	// ③ 反面教材：Hash Tag 用错，16 个 key 全聚一个槽
	run("sametag", func() {
		for _, style := range []string{"{product:42}:r%d", "product:{42}:r%d"} {
			slots := map[int]bool{}
			for i := 0; i < 16; i++ {
				key := fmt.Sprintf(style, i)
				slot, _ := c.ClusterKeySlot(ctx, key).Result()
				slots[int(slot)] = true
			}
			for s := range slots {
				fmt.Printf("写法 %-18s：16 个 key 落了 %d 个槽 → 槽 %d（主节点 %s）\n",
					style, len(slots), s, owners[s])
			}
		}
		fmt.Println("→ 花括号里的内容就是 Hash Tag：同 tag 强制同槽。这写法看着分了 16 片，")
		fmt.Println("  实际全压一台机器——分了内存，没分流量，还多 16 份元数据")
	})

	// ④ 写放大 / 读聚合实测
	run("fanout", func() {
		const logical = 500
		val := strings.Repeat("x", 200)
		shards := make([]string, 16)
		for j := range shards {
			shards[j] = fmt.Sprintf("product:42:r%d", j)
		}

		start := time.Now()
		for i := 0; i < logical; i++ {
			if err := c.Set(ctx, "product:42", val, 0).Err(); err != nil {
				panic(err)
			}
		}
		single := time.Since(start)

		start = time.Now()
		for i := 0; i < logical; i++ {
			pipe := c.Pipeline()
			for j := 0; j < 16; j++ {
				pipe.Set(ctx, shards[j], val, 0)
			}
			if _, err := pipe.Exec(ctx); err != nil {
				panic(err)
			}
		}
		fan := time.Since(start)

		start = time.Now()
		for i := 0; i < logical; i++ {
			if err := c.Get(ctx, "product:42").Err(); err != nil {
				panic(err)
			}
		}
		readOne := time.Since(start)

		start = time.Now()
		for i := 0; i < logical; i++ {
			pipe := c.Pipeline()
			for j := 0; j < 16; j++ {
				pipe.Get(ctx, shards[j])
			}
			if _, err := pipe.Exec(ctx); err != nil {
				panic(err)
			}
		}
		readAgg := time.Since(start)

		fmt.Printf("写：单 key %v/次；写 16 个分片 %v/次 → 写放大 %.1f 倍\n",
			single/time.Duration(logical), fan/time.Duration(logical),
			float64(fan)/float64(single))
		fmt.Printf("读：单 key %v/次；聚合 16 个分片 %v/次 → 读放大 %.1f 倍\n",
			readOne/time.Duration(logical), readAgg/time.Duration(logical),
			float64(readAgg)/float64(readOne))
		fmt.Println("（pipeline 已把 16 条命令压进 1 个来回，放大的是客户端 CPU、网络包数与服务端命令数）")
	})

	// ⑤ 主库写 → 从库可见：复制延迟实测
	run("lag", func() {
		slot, _ := c.ClusterKeySlot(ctx, "product:42").Result()
		owner := owners[int(slot)]
		replicaAddr := replicaOf(c, owner)
		fmt.Printf("product:42 在 %s，它的副本是 %s\n", owner, replicaAddr)
		rep := redis.NewClient(&redis.Options{Addr: replicaAddr})
		defer rep.Close()
		rep.Do(ctx, "READONLY")

		var lags []time.Duration
		for r := 0; r < 10; r++ {
			token := fmt.Sprintf("v%d", time.Now().UnixNano())
			start := time.Now()
			if err := c.Set(ctx, "product:42", token, 0).Err(); err != nil {
				panic(err)
			}
			for {
				v, err := rep.Get(ctx, "product:42").Result()
				if err == nil && v == token {
					break
				}
				if err != nil && err != redis.Nil {
					panic(err)
				}
				time.Sleep(100 * time.Microsecond)
			}
			lags = append(lags, time.Since(start))
		}
		sort.Slice(lags, func(i, j int) bool { return lags[i] < lags[j] })
		var sum time.Duration
		for _, l := range lags {
			sum += l
		}
		fmt.Printf("主写 → 从可见，10 轮：min %v / avg %v / max %v（含 100µs 轮询粒度）\n",
			lags[0], sum/time.Duration(len(lags)), lags[len(lags)-1])
		fmt.Println("→ 这就是「副本分片各副本短暂不一致」的实测下界：读副本的请求最多会看到上一个值")
	})

	// ⑥ 副本直读必须先 READONLY
	run("readonly", func() {
		slot, _ := c.ClusterKeySlot(ctx, "product:42").Result()
		replicaAddr := replicaOf(c, owners[int(slot)])
		rep := redis.NewClient(&redis.Options{Addr: replicaAddr})
		defer rep.Close()

		v, err := rep.Get(ctx, "product:42").Result()
		fmt.Printf("副本直读（未开 READONLY）→ value=%q err=%v\n", v, err)
		rep.Do(ctx, "READONLY")
		v, err = rep.Get(ctx, "product:42").Result()
		fmt.Printf("READONLY 后副本直读 → value=%q err=%v\n", v, err)
	})
}
