// 手工探针：list / load / stream。自动复跑请看 cmd/verify。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"luban424/client"
	"luban424/registry"
)

func main() {
	kind := flag.String("registry", "etcd", "etcd 或 consul")
	policy := flag.String("policy", "p2c", "p2c 或 round_robin")
	mode := flag.String("mode", "list", "list / load / stream")
	n := flag.Int("n", 100, "请求数")
	flag.Parse()

	var reg registry.Registry
	var err error
	if *kind == "etcd" {
		reg, err = registry.NewEtcd([]string{"127.0.0.1:2379"})
	} else {
		reg, err = registry.NewConsul("http://127.0.0.1:8500")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer reg.Close()

	c, err := client.New(reg, *policy)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer c.Close()
	time.Sleep(200 * time.Millisecond) // 等子连接 Ready

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	switch *mode {
	case "list":
		bs, stale, updates := c.View()
		fmt.Printf("view=%s stale=%v updates=%d\n", registry.FormatAddrs(bs), stale, updates)
	case "load":
		r := c.Load(ctx, *n)
		fmt.Printf("ok=%d failed=%d p50=%v p99=%v counts=%v\n", r.OK, r.Failed, r.P50, r.P99, r.Counts)
	case "stream":
		counts := c.Stream(ctx, true, *n)
		fmt.Printf("one-stream counts=%v\n", counts)
		counts = c.Stream(ctx, false, *n)
		fmt.Printf("new-stream counts=%v\n", counts)
	}
}
