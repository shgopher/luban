// 25.6 生产版：Redis 7.4.1 当多副本交汇点，Go 客户端做状态型 CRDT 的合并。
// 只读写 luban256: 前缀的键；restore 只删本演示自己创建的键。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/logging"
)

var ownKeys = []string{
	"luban256:ctr:R0", "luban256:ctr:R1", "luban256:ctr:R2",
	"luban256:orset:add:x", "luban256:orset:add:y",
	"luban256:orset:rm:x", "luban256:orset:rm:y",
	"luban256:merged",
}

func client(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 2e9})
}

func delOwn(ctx context.Context, r *redis.Client) (int64, error) {
	return r.Del(ctx, ownKeys...).Result()
}

func seed(ctx context.Context, r *redis.Client) error {
	if _, err := delOwn(ctx, r); err != nil {
		return err
	}
	// 三台设备离线时各自累加；Redis 的 INCRBY 是原子的，等价于 G-Counter 的本槽自增。
	for k, v := range map[string]int{"luban256:ctr:R0": 1, "luban256:ctr:R1": 10, "luban256:ctr:R2": 2} {
		if err := r.Set(ctx, k, v, 0).Err(); err != nil {
			return err
		}
	}
	// A：加 x(tag a1)、加 y(tag a2)；B：加 x(tag b1)，并删掉自己见过的 a1。
	for k, tags := range map[string][]string{
		"luban256:orset:add:x": {"a1", "b1"},
		"luban256:orset:add:y": {"a2"},
		"luban256:orset:rm:x":  {"a1"},
	} {
		args := make([]any, len(tags))
		for i, t := range tags {
			args[i] = t
		}
		if err := r.SAdd(ctx, k, args...).Err(); err != nil {
			return err
		}
	}
	fmt.Println("seed：写入 R0=1 R1=10 R2=2；add:x={a1,b1} add:y={a2} rm:x={a1}")
	return nil
}

func merge(ctx context.Context, r *redis.Client, write bool) error {
	total := 0
	var slots []string
	for _, rep := range []string{"R0", "R1", "R2"} {
		n, err := r.Get(ctx, "luban256:ctr:"+rep).Int()
		if err != nil {
			return fmt.Errorf("GET ctr/%s: %w", rep, err)
		}
		total += n
		slots = append(slots, rep+"="+strconv.Itoa(n))
	}
	fmt.Printf("G-Counter 合并值=%d（%s）\n", total, strings.Join(slots, " "))

	var visible []string
	for _, elem := range []string{"x", "y"} {
		adds, err := r.SMembers(ctx, "luban256:orset:add:"+elem).Result()
		if err != nil {
			return fmt.Errorf("SMEMBERS add/%s: %w", elem, err)
		}
		rms, err := r.SMembers(ctx, "luban256:orset:rm:"+elem).Result()
		if err != nil {
			return fmt.Errorf("SMEMBERS rm/%s: %w", elem, err)
		}
		sort.Strings(adds)
		sort.Strings(rms)
		removed := map[string]bool{}
		for _, t := range rms {
			removed[t] = true
		}
		var live []string
		for _, t := range adds {
			if !removed[t] {
				live = append(live, t)
			}
		}
		if len(live) > 0 {
			visible = append(visible, elem)
		}
		fmt.Printf("OR-Set %s：add={%s} rm={%s} 可见=%t\n", elem, strings.Join(adds, ","), strings.Join(rms, ","), len(live) > 0)
	}
	fmt.Printf("OR-Set 合并可见=%v\n", visible)
	if !write {
		fmt.Println("dry-run：不写 luban256:merged")
		return nil
	}
	if err := r.HSet(ctx, "luban256:merged", map[string]any{
		"gcounter": strconv.Itoa(total),
		"orset":    strings.Join(visible, ","),
	}).Err(); err != nil {
		return err
	}
	got, err := r.HGetAll(ctx, "luban256:merged").Result()
	if err != nil {
		return err
	}
	fmt.Printf("写回 luban256:merged = %v\n", got)
	return nil
}

func main() {
	logging.Disable() // 客户端的连接池重试日志带时间戳，关掉它让两端回显可逐字对拍
	mode := flag.String("mode", "merge", "seed | merge | dry | wrongtype | down | restore")
	addr := flag.String("addr", "127.0.0.1:56386", "Redis 地址")
	flag.Parse()

	ctx := context.Background()
	r := client(*addr)
	defer r.Close()

	if *mode == "down" {
		r = client("127.0.0.1:56387") // 故意指向未监听端口，制造真实拒连
		defer r.Close()
	}
	if err := r.Ping(ctx).Err(); err != nil {
		fmt.Fprintln(os.Stderr, "连接 Redis 失败：", err)
		os.Exit(2)
	}

	var err error
	switch *mode {
	case "seed":
		err = seed(ctx, r)
	case "merge":
		err = merge(ctx, r, true)
	case "dry":
		err = merge(ctx, r, false)
	case "wrongtype":
		// 真实失败路径：把集合键写成字符串，SMEMBERS 会报 WRONGTYPE。
		if e := r.Set(ctx, "luban256:orset:add:x", "oops", 0).Err(); e != nil {
			err = e
		} else {
			err = merge(ctx, r, false)
		}
	case "restore":
		var n int64
		n, err = delOwn(ctx, r)
		fmt.Printf("restore：删除本演示自己的 %d 个键\n", n)
	default:
		err = errors.New("未知 mode: " + *mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "失败：", err)
		os.Exit(3)
	}
}
