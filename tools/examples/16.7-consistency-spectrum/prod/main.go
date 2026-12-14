package main

import (
	"context"
	"fmt"
	"os"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

func main() {
	endpoint := os.Getenv("ETCD_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:12379"
	}
	mode := os.Getenv("MODE") // put / lget / sget
	key := os.Getenv("KEY")
	if key == "" {
		key = "order:7"
	}
	val := os.Getenv("VAL")

	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{endpoint},
		DialTimeout: 2 * time.Second,
		Logger:      zap.NewNop(), // 关掉客户端重试日志，保留可判断的命令与结果
	})
	if err != nil {
		fmt.Println("CONNECT ERROR:", err)
		os.Exit(1)
	}
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	switch mode {
	case "put":
		_, err = cli.Put(ctx, key, val)
		if err != nil {
			fmt.Printf("PUT(quorum) %s=%s → ERROR: %v\n", key, val, err)
			os.Exit(2)
		}
		fmt.Printf("PUT(quorum) %s=%s → OK\n", key, val)
	case "lget":
		resp, e := cli.Get(ctx, key)
		err = e
		if err != nil {
			fmt.Printf("GET(linearizable) %s → ERROR: %v\n", key, err)
			os.Exit(2)
		}
		v := "<empty>"
		if len(resp.Kvs) > 0 {
			v = string(resp.Kvs[0].Value)
		}
		fmt.Printf("GET(linearizable) %s → %s\n", key, v)
	case "sget":
		resp, e := cli.Get(ctx, key, clientv3.WithSerializable())
		err = e
		if err != nil {
			fmt.Printf("GET(serializable) %s → ERROR: %v\n", key, err)
			os.Exit(2)
		}
		v := "<empty>"
		if len(resp.Kvs) > 0 {
			v = string(resp.Kvs[0].Value)
		}
		fmt.Printf("GET(serializable) %s → %s\n", key, v)
	default:
		fmt.Println("MODE must be put / lget / sget")
		os.Exit(1)
	}
}
