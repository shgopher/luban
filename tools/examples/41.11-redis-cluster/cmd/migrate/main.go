// 41.11 生产版实验③：把「迁移一个槽」的五步真的跑一遍，同时在源节点上挂一个探针，
// 量每次 MIGRATE 期间源节点被卡住多久。
//
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/c411-migrate -slot=12182 -keys=2000
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/c411-migrate -slot=12182 -big=200000
package main

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func cli(addr string) *redis.Client { return redis.NewClient(&redis.Options{Addr: addr}) }

// 从 CLUSTER NODES 里解析出「节点 ID → 地址」「地址 → 节点 ID」和主节点列表。
func nodes(c *redis.Client) (id2addr, addr2id map[string]string, masters []string) {
	out, err := c.ClusterNodes(ctx).Result()
	if err != nil {
		panic(err)
	}
	id2addr, addr2id = map[string]string{}, map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		addr := strings.Split(f[1], "@")[0]
		id2addr[f[0]] = addr
		addr2id[addr] = f[0]
		if strings.Contains(f[2], "master") {
			masters = append(masters, addr)
		}
	}
	return
}

func main() {
	slotN := flag.Int("slot", 12182, "要迁移的槽号")
	keys := flag.Int("keys", 2000, "先在槽里铺多少个 key")
	big := flag.Int("big", 0, "另建一个 N 个 field 的大 hash 一起迁（0=不建）")
	tag := flag.String("tag", "", "把数据钉在这个槽里的 Hash Tag（如 12182）")
	seed := flag.String("seed", "172.31.0.10:7000", "种子节点")
	flag.Parse()

	seedCli := cli(*seed)
	_, addr2id, masters := nodes(seedCli)
	owner, err := seedCli.ClusterSlots(ctx).Result()
	if err != nil {
		panic(err)
	}
	src := ""
	for _, s := range owner {
		if *slotN >= s.Start && *slotN <= s.End {
			src = strings.Split(s.Nodes[0].Addr, "@")[0]
		}
	}
	tgt := ""
	for _, m := range masters {
		if m != src {
			tgt = m
			break
		}
	}
	fmt.Printf("槽 %d 当前属主=%s 迁移目标=%s\n", *slotN, src, tgt)

	sc, tc := cli(src), cli(tgt)

	// 铺数据：所有 key 都落在同一个槽里（Hash Tag 把槽钉住，只影响演示，不影响迁移本身）
	if *keys > 0 {
		for i := 0; i < *keys; i++ {
			k := fmt.Sprintf("{%s}k%d", *tag, i)
			if *tag == "" {
				k = fmt.Sprintf("{%d}k%d", *slotN, i)
			}
			sc.Set(ctx, k, strings.Repeat("x", 64), 0)
		}
	}
	if *big > 0 {
		field := map[string]interface{}{}
		for i := 0; i < *big; i++ {
			field[fmt.Sprintf("f%d", i)] = strings.Repeat("y", 96)
		}
		bigKey := "bigblob"
		if *tag != "" {
			bigKey = "{" + *tag + "}bigblob"
		}
		sc.HSet(ctx, bigKey, field)
		fmt.Printf("已写入大 hash %s：%d 个 field（约 %d MB）\n", bigKey, *big, *big*100/1024/1024)
	}
	n0 := sc.ClusterCountKeysInSlot(ctx, *slotN).Val()
	fmt.Printf("迁移前：属主节点上这个槽有 %d 个 key\n", n0)

	// 探针：每 200µs 发一个 GET 小 key，记录最长一次。
	var mu sync.Mutex
	worst := time.Duration(0)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			t0 := time.Now()
			sc.Ping(ctx).Err() // PING 也走主线程：它慢就说明主线程被占住了
			d := time.Since(t0)
			mu.Lock()
			if d > worst {
				worst = d
			}
			mu.Unlock()
			time.Sleep(200 * time.Microsecond)
		}
	}()
	reset := func() time.Duration {
		mu.Lock()
		d := worst
		worst = 0
		mu.Unlock()
		return d
	}

	// 第 1-2 步：两边各自标记「正在导入 / 正在迁出」
	if err := tc.Do(ctx, "CLUSTER", "SETSLOT", *slotN, "IMPORTING", addr2id[src]).Err(); err != nil {
		fmt.Println("SETSLOT IMPORTING 失败:", err)
	}
	if err := sc.Do(ctx, "CLUSTER", "SETSLOT", *slotN, "MIGRATING", addr2id[tgt]).Err(); err != nil {
		fmt.Println("SETSLOT MIGRATING 失败:", err)
	}
	fmt.Println("第 1-2 步：目标节点标记 importing，源节点标记 migrating")

	// 第 3-4 步：取一批、搬一批，直到空
	total := 0
	batch := 0
	var migrateTimes []time.Duration
	for {
		ks, err := sc.ClusterGetKeysInSlot(ctx, *slotN, 100).Result()
		if err != nil || len(ks) == 0 {
			break
		}
		batch++
		reset()
		t0 := time.Now()
		host, port, _ := strings.Cut(tgt, ":")
		args := []interface{}{"MIGRATE", host, port, "", 0, 5000, "KEYS"}
		for _, k := range ks {
			args = append(args, k)
		}
		if err := sc.Do(ctx, args...).Err(); err != nil {
			fmt.Printf("MIGRATE 失败: %v\n", err)
			break
		}
		d := time.Since(t0)
		migrateTimes = append(migrateTimes, d)
		total += len(ks)
		mu.Lock()
		probe := worst
		mu.Unlock()
		mu.Lock()
		worst = 0
		mu.Unlock()
		if batch < 3 || d > 10*time.Millisecond || len(ks) < 100 {
			fmt.Printf("  第 %2d 批：搬 %3d 个 key，MIGRATE 耗时 %-8v 同期探针最长 %v\n", batch, len(ks), d.Round(time.Microsecond), probe.Round(time.Microsecond))
		}
	}
	sort.Slice(migrateTimes, func(i, j int) bool { return migrateTimes[i] < migrateTimes[j] })
	if len(migrateTimes) > 0 {
		fmt.Printf("第 3-4 步：共 %d 批 %d 个 key；单批 MIGRATE 中位 %v、最长 %v\n",
			batch, total, migrateTimes[len(migrateTimes)/2].Round(time.Microsecond), migrateTimes[len(migrateTimes)-1].Round(time.Microsecond))
	}

	// 第 5 步：把槽归属正式改到目标节点（每个主节点都要知道）
	for _, m := range masters {
		cli(m).Do(ctx, "CLUSTER", "SETSLOT", *slotN, "NODE", addr2id[tgt])
	}
	close(stop)
	wg.Wait()
	fmt.Printf("第 5 步：SETSLOT NODE %s，迁移完成\n", tgt)
	fmt.Printf("迁移后：源节点剩 %d 个 key，目标节点有 %d 个 key\n",
		sc.ClusterCountKeysInSlot(ctx, *slotN).Val(), tc.ClusterCountKeysInSlot(ctx, *slotN).Val())
}
