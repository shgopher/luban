package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// 同一个任务——「给任务分配全局唯一序号」——在三种控制面形态下各跑一遍。
// central : 一个 Redis 集中分配，全局唯一的代价是单点。
// local   : 每个节点按自己的 nodeID 前缀在本地分配，无单点的代价是冲突。
// sharded : 按 key 取模分到多个 Redis，故障域缩小到一片。

var shards = []string{"127.0.0.1:16380", "127.0.0.1:16381", "127.0.0.1:16382"}

// incr 用标准库手写 RESP 协议发一条 INCR，避免拉第三方依赖。
func incr(addr, key string) (int, error) {
	c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(500 * time.Millisecond))
	cmd := fmt.Sprintf("*2\r\n$4\r\nINCR\r\n$%d\r\n%s\r\n", len(key), key)
	if _, err := c.Write([]byte(cmd)); err != nil {
		return 0, err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return 0, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "-") {
		return 0, fmt.Errorf("redis error")
	}
	return strconv.Atoi(strings.TrimPrefix(line, ":"))
}

// classify 只输出错误类别，不输出带地址/时间的原始串，保证两端逐字一致。
func classify(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"):
		return "connection-refused"
	case strings.Contains(s, "timeout"):
		return "timeout"
	case strings.Contains(s, "redis error"):
		return "redis-error"
	default:
		return "other"
	}
}

// central 所有 worker 共用一个 Redis key；停掉 Redis 即全部失败。
func central() {
	seen := map[int]bool{}
	for w := 0; w < 4; w++ {
		for i := 0; i < 25; i++ {
			n, err := incr("127.0.0.1:16379", "central:seq")
			if err != nil {
				fmt.Printf("central workers=4 per=25 acquired=%d err=%s\n", len(seen), classify(err))
				os.Exit(2) // 集中式没有本地退路，单点不可用就是硬失败
			}
			seen[n] = true
		}
	}
	fmt.Printf("central workers=4 per=25 acquired=%d unique=%d dup=0\n", len(seen), len(seen))
}

// local 每个节点只用 nodeID*1000+本地序号，不访问 Redis。
// collide=true 模拟两个节点用了同一个 nodeID：分配仍然继续，但产生重复。
func local(collide bool) {
	seen := map[int]bool{}
	dup := 0
	for w := 0; w < 4; w++ {
		node := w
		if collide && w == 3 {
			node = 0
		}
		for i := 0; i < 25; i++ {
			id := node*1000 + i
			if seen[id] {
				dup++
			}
			seen[id] = true
		}
	}
	if collide {
		fmt.Printf("local-collision nodes=4 per=25 total=100 unique=%d dup=%d\n", len(seen), dup)
	} else {
		fmt.Printf("local workers=4 per=25 total=100 unique=%d dup=%d\n", len(seen), dup)
	}
}

// sharded 按 key%3 路由到三个 Redis；停掉一片时只有该片的 key 失败。
func sharded() {
	ok, fail := 0, 0
	for i := 0; i < 90; i++ {
		key := fmt.Sprintf("shard:%d", i%3)
		if _, err := incr(shards[i%3], key); err != nil {
			fail++
		} else {
			ok++
		}
	}
	fmt.Printf("sharded keys=90 shards=3 ok=%d fail=%d\n", ok, fail)
}

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "central":
		central()
	case "local":
		local(false)
	case "collision":
		local(true)
	case "sharded":
		sharded()
	default:
		central()
		local(false)
		local(true)
		sharded()
	}
}
