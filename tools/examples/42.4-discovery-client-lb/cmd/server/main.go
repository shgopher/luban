// 服务提供者：真实监听 TCP 端口，并把地址写进真实注册中心。
// SIGTERM = 优雅下线（反注册）；SIGKILL = 突然死亡（不会反注册，只能等租约/健康检查）。
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "luban424/proto"
	"luban424/registry"

	"google.golang.org/grpc"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18081", "监听地址")
	delay := flag.Int("delay", 2, "模拟业务耗时(ms)")
	zone := flag.String("zone", "az1", "可用区标签")
	kind := flag.String("registry", "etcd", "etcd 或 consul")
	etcdEP := flag.String("etcd", "127.0.0.1:2379", "etcd endpoints")
	consulAddr := flag.String("consul", "http://127.0.0.1:8500", "consul HTTP 地址")
	flag.Parse()

	var reg registry.Registry
	var err error
	if *kind == "etcd" {
		reg, err = registry.NewEtcd([]string{*etcdEP})
	} else {
		reg, err = registry.NewConsul(*consulAddr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "registry:", err)
		os.Exit(1)
	}
	defer reg.Close()

	b := registry.Backend{Addr: *addr, DelayMS: *delay, Zone: *zone}
	unregister, err := reg.Register(context.Background(), b)
	if err != nil {
		fmt.Fprintln(os.Stderr, "register:", err)
		os.Exit(1)
	}

	lis, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "listen:", err)
		os.Exit(1)
	}
	srv := grpc.NewServer()
	pb.RegisterOrdersServer(srv, &orders{backend: *addr, delay: time.Duration(*delay) * time.Millisecond})
	go func() {
		if err := srv.Serve(lis); err != nil {
			fmt.Fprintln(os.Stderr, "serve:", err)
		}
	}()
	fmt.Printf("registered %s to %s, serving\n", b, reg.Name())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
	fmt.Printf("%s got SIGTERM: graceful stop then deregister\n", *addr)
	srv.GracefulStop()
	if err := unregister(); err != nil {
		fmt.Fprintln(os.Stderr, "unregister:", err)
	}
}

func queueFlag(user string) int32 {
	if user == "queue" {
		return 1
	}
	return 0
}

type orders struct {
	pb.UnimplementedOrdersServer
	backend string
	delay   time.Duration
}

func (o *orders) Get(_ context.Context, _ *pb.GetRequest) (*pb.GetResponse, error) {
	time.Sleep(o.delay)
	return &pb.GetResponse{Backend: o.backend, ServerDelayMs: int32(o.delay / time.Millisecond)}, nil
}

func (o *orders) Chat(stream pb.Orders_ChatServer) error {
	for {
		req, err := stream.Recv()
		if err != nil {
			return err
		}
		time.Sleep(o.delay)
		if err := stream.Send(&pb.GetResponse{Backend: o.backend, ServerDelayMs: int32(o.delay / time.Millisecond), QueueMs: queueFlag(req.GetUser())}); err != nil {
			return err
		}
	}
}
