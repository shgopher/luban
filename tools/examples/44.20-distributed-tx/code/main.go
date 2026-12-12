// 生产版演示：把 Percolator 的锁与提交记录放进真实 KV（Redis 7.4）里。
// 用 go-redis v9.7.3；子命令 write / commit / get / ttl 分别模拟写者、提交、读者、运维。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const prefix = "luban4420"

var (
	rdb    *redis.Client
	ctx    = context.Background()
	dryRun = os.Getenv("DRY_RUN") == "1"
)

func lockKey(k string) string      { return prefix + ":lock:" + k }
func dataKey(t, k string) string   { return prefix + ":data:" + t + ":" + k }
func commitKey(t, k string) string { return prefix + ":commit:" + t + ":" + k }
func txnKeysKey(t string) string   { return prefix + ":txn:" + t + ":keys" }

// commitPrimaryLua：写提交记录与删主键锁必须在同一个原子动作里完成。
var commitPrimaryLua = redis.NewScript(`
local lk = redis.call('GET', KEYS[1])
if not lk or string.sub(lk, 1, #ARGV[1]) ~= ARGV[1] then return 0 end
redis.call('SET', KEYS[2], ARGV[2], 'EX', ARGV[3])
redis.call('DEL', KEYS[1])
return 1
`)

// resolveLua：读者替写者前滚或回滚整笔事务，同样要原子执行。
// ARGV: txn, "commit"/"rollback", commitTS
var resolveLua = redis.NewScript(`
local keys = redis.call('SMEMBERS', KEYS[1])
for _, k in ipairs(keys) do
  local lk = redis.call('GET', KEYS[2] .. k)
  if lk and string.sub(lk, 1, #ARGV[1]) == ARGV[1] then
    if ARGV[2] == 'commit' then
      redis.call('SET', KEYS[3] .. ARGV[1] .. ':' .. k, ARGV[3], 'EX', ARGV[4])
    else
      redis.call('DEL', KEYS[4] .. ARGV[1] .. ':' .. k)
    end
    redis.call('DEL', KEYS[2] .. k)
  end
end
return #keys
`)

func write(txn, primary string, keys, vals []string, ttl int) error {
	// prewrite：先写临时值，再上锁；SET NX EX = 键不存在才写，并带 TTL 秒。
	for i, k := range keys {
		if dryRun {
			fmt.Printf("DRY-RUN SET %s %s EX 60 / SET %s %s|%s EX %d\n", dataKey(txn, k), vals[i], lockKey(k), txn, primary, ttl)
		} else {
			if ok, err := rdb.SetNX(ctx, lockKey(k), txn+"|"+primary, time.Duration(ttl)*time.Second).Result(); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("写写冲突：%s 上已有锁", k)
			}
			if err := rdb.Set(ctx, dataKey(txn, k), vals[i], 60*time.Second).Err(); err != nil {
				return err
			}
			rdb.SAdd(ctx, txnKeysKey(txn), k)
		}
	}
	if dryRun {
		fmt.Println("DRY-RUN 结束：未向 Redis 写入任何 key")
		return nil
	}
	fmt.Printf("PREWRITE ok txn=%s primary=%s keys=%v ttl=%ds\n", txn, primary, keys, ttl)
	if os.Getenv("FAIL_AFTER_PREWRITE") == "1" {
		fmt.Println("FAILPOINT：写者在此退出，模拟进程崩溃（锁留在 Redis 等 TTL）")
		os.Exit(3)
	}
	return nil
}

func commitPrimary(txn, primary, ts string, ttl int) error {
	if dryRun {
		fmt.Printf("DRY-RUN EVAL commitPrimary %s -> %s\n", lockKey(primary), commitKey(txn, primary))
		return nil
	}
	n, err := commitPrimaryLua.Run(ctx, rdb, []string{lockKey(primary), commitKey(txn, primary)}, txn, ts, "60").Int()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("主键锁不属于 %s，或已被清理", txn)
	}
	fmt.Printf("COMMIT-PRIMARY ok txn=%s primary=%s ts=%s（提交记录与删锁一步完成）\n", txn, primary, ts)
	return nil
}

func get(txnHint, k string) error {
	if dryRun {
		fmt.Printf("DRY-RUN GET %s / %s\n", lockKey(k), commitKey(txnHint, k))
		return nil
	}
	lockVal, err := rdb.Get(ctx, lockKey(k)).Result()
	if err == redis.Nil {
		return printVisible(txnHint, k)
	}
	if err != nil {
		return err
	}
	parts := strings.SplitN(lockVal, "|", 2)
	if len(parts) != 2 {
		return fmt.Errorf("锁内容格式错误：%q", lockVal)
	}
	txn, primary := parts[0], parts[1]
	fmt.Printf("READ %s：遇到锁 txn=%s primary=%s\n", k, txn, primary)
	_, pErr := rdb.Get(ctx, lockKey(primary)).Result()
	decision := ""
	ts := ""
	if pErr == redis.Nil {
		if v, cErr := rdb.Get(ctx, commitKey(txn, primary)).Result(); cErr == nil {
			decision, ts = "commit", v
		} else {
			decision = "rollback"
		}
	} else if pErr == nil {
		fmt.Println("BLOCKED：主键锁还在，决定未出；读者不能自己猜")
		return nil
	} else {
		return pErr
	}
	ttl, _ := rdb.TTL(ctx, lockKey(primary)).Result()
	n, err := resolveLua.Run(ctx, rdb,
		[]string{txnKeysKey(txn), prefix + ":lock:", prefix + ":commit:", prefix + ":data:"},
		txn, decision, ts, "60").Int()
	if err != nil {
		return err
	}
	fmt.Printf("RESOLVE %s：%s 处理 %d 个键（主键锁 TTL=%v）\n", txn, decision, n, ttl)
	return printVisible(txn, k)
}

func printVisible(txn, k string) error {
	v, err := rdb.Get(ctx, commitKey(txn, k)).Result()
	if err == redis.Nil {
		fmt.Printf("READ %s = <旧值>（没有提交记录，data 里的临时值不外泄）\n", k)
		return nil
	}
	if err != nil {
		return err
	}
	data, _ := rdb.Get(ctx, dataKey(txn, k)).Result()
	fmt.Printf("READ %s = %s（commitTS=%s）\n", k, data, v)
	return nil
}

func main() {
	addr := flag.String("redis", "127.0.0.1:33220", "Redis 地址")
	cmd := flag.String("cmd", "get", "write / commit / get / ttl")
	txn := flag.String("txn", "T1", "事务号")
	primary := flag.String("primary", "acct:2", "主键")
	keys := flag.String("keys", "acct:1,acct:2", "逗号分隔的键")
	vals := flag.String("vals", "扣100,加100", "逗号分隔的值")
	ts := flag.String("ts", "100", "提交时间戳")
	ttl := flag.Int("ttl", 5, "锁 TTL（秒）")
	flag.Parse()

	rdb = redis.NewClient(&redis.Options{Addr: *addr, DialTimeout: 2 * time.Second})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("ERROR 连接 Redis %s 失败：%v\n", *addr, err)
		os.Exit(2)
	}
	var err error
	switch *cmd {
	case "write":
		err = write(*txn, *primary, strings.Split(*keys, ","), strings.Split(*vals, ","), *ttl)
	case "commit":
		err = commitPrimary(*txn, *primary, *ts, *ttl)
	case "get":
		err = get(*txn, flag.Arg(0))
	case "ttl":
		var d time.Duration
		d, err = rdb.TTL(ctx, lockKey(flag.Arg(0))).Result()
		fmt.Printf("TTL %s = %v\n", flag.Arg(0), d)
	default:
		err = fmt.Errorf("未知子命令 %q", *cmd)
	}
	if err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}
}
