// seed 往专用 Redis 里灌演示数据：2000 个物品特征、热门榜、类目标签、新内容流。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"luban631/internal/redisx"
)

type feature struct {
	ID      string  `json:"id"`
	Cat     string  `json:"cat"`
	Quality float64 `json:"quality"`
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	cli := &redisx.Client{Addr: addr}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 这是专用演示实例（luban631-redis），清空不碰别的数据。
	if _, err := cli.Do(ctx, "FLUSHDB"); err != nil {
		fmt.Printf("FLUSHDB 失败：%v\n", err)
		os.Exit(1)
	}

	cats := []string{"数码", "服饰", "美食", "运动", "图书"}
	const total = 2000
	var cmds [][]string

	for i := 0; i < total; i++ {
		id := strconv.Itoa(1001 + i)
		cat := cats[i%len(cats)]
		quality := 0.10 + float64((i*37+11)%90)/100 // 0.10 ~ 0.99，确定性
		b, _ := json.Marshal(feature{ID: id, Cat: cat, Quality: quality})
		cmds = append(cmds, []string{"SET", "rec:item:" + id, string(b)})
		cmds = append(cmds, []string{"SADD", "rec:tag:" + cat, id})
		if i < 600 { // 热门榜：质量最高的前 600 个，按 quality 排序
			cmds = append(cmds, []string{"ZADD", "rec:hot", fmt.Sprintf("%.2f", quality), id})
		}
		if i >= 1600 { // 新内容流：最后 400 个
			cmds = append(cmds, []string{"RPUSH", "rec:fresh", id})
		}
	}
	cmds = append(cmds,
		[]string{"SADD", "rec:user:u1:tags", "数码", "运动"},
		[]string{"SET", "rec:cfg:mode", "full"},
	)

	// 每 500 条一批管道写入，避免一条一条来回。
	const batch = 500
	for start := 0; start < len(cmds); start += batch {
		end := start + batch
		if end > len(cmds) {
			end = len(cmds)
		}
		if _, err := cli.Pipeline(ctx, cmds[start:end]); err != nil {
			fmt.Printf("写入第 %d 批失败：%v\n", start/batch+1, err)
			os.Exit(1)
		}
	}
	fmt.Printf("seed ok: items=%d hot=600 fresh=400 tags=%d user_tags=u1:数码,运动 mode=full\n",
		total, len(cats))
}
