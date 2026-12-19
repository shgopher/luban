package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func loadPool(path string) *x509.CertPool {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read %s: %v", path, err)
	}
	p := x509.NewCertPool()
	if !p.AppendCertsFromPEM(b) {
		log.Fatalf("append pem %s failed", path)
	}
	return p
}

func peerIdentity(ctx context.Context) (string, []string, bool) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return "", nil, false
	}
	ti, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(ti.State.PeerCertificates) == 0 {
		return "", nil, false
	}
	leaf := ti.State.PeerCertificates[0]
	var uris []string
	for _, u := range leaf.URIs {
		uris = append(uris, u.String())
	}
	return leaf.Subject.CommonName, uris, true
}

func main() {
	mode := flag.String("mode", "server", "server|client")
	addr := flag.String("addr", "127.0.0.1:50051", "listen or dial address")
	ca := flag.String("ca", "certs/ca.crt", "CA cert path")
	cert := flag.String("cert", "", "client cert path")
	key := flag.String("key", "", "client key path")
	serverName := flag.String("server-name", "localhost", "TLS ServerName to verify")
	flag.Parse()

	switch *mode {
	case "server":
		srvCert, err := tls.LoadX509KeyPair("certs/server.crt", "certs/server.key")
		if err != nil {
			log.Fatalf("load server cert: %v", err)
		}
		tlsCfg := &tls.Config{
			Certificates: []tls.Certificate{srvCert},
			ClientAuth:   tls.RequireAndVerifyClientCert,
			ClientCAs:    loadPool("certs/ca.crt"),
			MinVersion:   tls.VersionTLS12,
		}
		authz := func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			cn, uris, ok := peerIdentity(ctx)
			allowed := false
			for _, u := range uris {
				if u == "spiffe://shop.example.com/service/order" {
					allowed = true
				}
			}
			log.Printf("RPC %s peerCN=%q peerURIs=%v allowed=%v", info.FullMethod, cn, uris, allowed)
			if !ok || !allowed {
				return nil, status.Errorf(codes.PermissionDenied, "peer identity is not authorized: CN=%q URIs=%v", cn, uris)
			}
			return handler(ctx, req)
		}
		s := grpc.NewServer(grpc.Creds(credentials.NewTLS(tlsCfg)), grpc.UnaryInterceptor(authz))
		healthpb.RegisterHealthServer(s, &healthServer{})
		lis, err := net.Listen("tcp", *addr)
		if err != nil {
			log.Fatalf("listen: %v", err)
		}
		log.Printf("gRPC mTLS server listening on %s (RequireAndVerifyClientCert)", *addr)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("serve: %v", err)
		}
	case "client":
		tlsCfg := &tls.Config{
			RootCAs:    loadPool(*ca),
			ServerName: *serverName,
			MinVersion: tls.VersionTLS12,
		}
		if *cert != "" && *key != "" {
			cc, err := tls.LoadX509KeyPair(*cert, *key)
			if err != nil {
				log.Fatalf("load client cert: %v", err)
			}
			tlsCfg.Certificates = []tls.Certificate{cc}
		}
		conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
		if err != nil {
			log.Fatalf("new client: %v", err)
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
		if err != nil {
			st, _ := status.FromError(err)
			fmt.Printf("ERROR code=%s message=%s\n", st.Code(), st.Message())
			return
		}
		fmt.Printf("OK health=%s\n", resp.GetStatus())
	default:
		log.Fatalf("unknown mode %s", *mode)
	}
}

type healthServer struct{ healthpb.UnimplementedHealthServer }

func (h *healthServer) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}
