package main

import (
	"context"
	"flag"
	"log"
	"net"
	"time"

	"example.com/luban/hello/gen"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

var (
	addr         = flag.String("addr", "127.0.0.1:50051", "listen address")
	reflectionOn = flag.Bool("reflection", true, "enable gRPC reflection for grpcurl")
)

type greeter struct {
	gen.UnimplementedGreeterServer
}

func (s *greeter) SayHello(ctx context.Context, req *gen.HelloRequest) (*gen.HelloReply, error) {
	if req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "name 不能为空")
	}
	if req.GetName() == "slow" {
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return nil, status.FromContextError(ctx.Err()).Err()
		}
	}
	return &gen.HelloReply{Message: "Hello, " + req.GetName()}, nil
}

func main() {
	flag.Parse()
	lis, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	s := grpc.NewServer()
	gen.RegisterGreeterServer(s, &greeter{})
	if *reflectionOn {
		reflection.Register(s)
	}
	log.Printf("listening on %s reflection=%t", *addr, *reflectionOn)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
