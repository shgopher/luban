package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"example.com/luban/hello/gen"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	addr    = flag.String("addr", "127.0.0.1:50051", "server address")
	name    = flag.String("name", "Ada", "name to greet")
	timeout = flag.Duration("timeout", 2*time.Second, "client deadline")
)

func main() {
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Printf("dial error: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	reply, err := gen.NewGreeterClient(conn).SayHello(ctx, &gen.HelloRequest{Name: *name})
	if err != nil {
		fmt.Printf("err=%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("reply=%q\n", reply.GetMessage())
}
