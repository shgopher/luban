// 哨兵感知的 Go 客户端：超时 + 重试退避 + 故障切换（对应 41.10 生产版一节）。
//
// 客户端不做三件事，哨兵切主后它会一直撞旧主库：
//  1. 从哨兵拿主库地址（NewFailoverClient 内部完成）；
//  2. 给每次操作挂超时（Dial/Read/Write Timeout + 单条 context deadline）；
//  3. 失败后按退避重试（MinRetryBackoff → MaxRetryBackoff 逐步拉长）。
//
// 跑法：先 ./setup.sh 起环境，再 go run ./client；
// 运行中途另一个终端执行 redis-cli -p 6410 shutdown nosave 杀掉主库，
// 观察输出：写失败 → 退避重试 → 新主上继续成功；最后打印成功 / 失败计数与失败窗口。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	totalWrites = 60                     // 共写 60 条
	writeEvery  = 200 * time.Millisecond // 每 200ms 一条
	opTimeout   = 3 * time.Second        // 单条命令的超时：不能无限等
)

func main() {
	rdb := redis.NewFailoverClient(&redis.FailoverOptions{
		MasterName:      "mymaster",                      // 哨兵里配的集群名
		SentinelAddrs:   []string{"127.0.0.1:26379"},      // 哨兵地址：主库地址从这里拿
		DialTimeout:     2 * time.Second,                  // 建连超时
		ReadTimeout:     1 * time.Second,                  // 读超时
		WriteTimeout:    1 * time.Second,                  // 写超时
		MaxRetries:      8,                                // 单条命令最多重试 8 次
		MinRetryBackoff: 100 * time.Millisecond,           // 退避下限：第一次重试等 100ms
		MaxRetryBackoff: 2 * time.Second,                  // 退避上限：间隔逐步拉到 2s
	})
	ctx := context.Background()

	var ok, failed int
	var firstFailAt, lastFailAt time.Time
	for i := 1; i <= totalWrites; i++ {
		opCtx, cancel := context.WithTimeout(ctx, opTimeout)
		start := time.Now()
		err := rdb.Set(opCtx, fmt.Sprintf("ha:probe:%d", i), i, 0).Err()
		elapsed := time.Since(start).Round(time.Millisecond)
		if err != nil {
			failed++
			if firstFailAt.IsZero() {
				firstFailAt = start
			}
			lastFailAt = time.Now()
			fmt.Printf("i=%02d  ✗ %v（耗时 %s）\n", i, err, elapsed)
		} else {
			ok++
			fmt.Printf("i=%02d  ✓（耗时 %s）\n", i, elapsed)
		}
		cancel()
		time.Sleep(writeEvery)
	}

	fmt.Printf("\n共 %d 条：成功 %d，失败 %d\n", totalWrites, ok, failed)
	if !firstFailAt.IsZero() {
		fmt.Printf("失败窗口：第 1 次失败到最后一次失败约 %s\n",
			lastFailAt.Sub(firstFailAt).Round(100*time.Millisecond))
	}
	fmt.Println("用 redis-cli -p 26379 sentinel get-master-addr-by-name mymaster 看新主库地址。")
}
