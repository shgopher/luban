// 47.8 生产版的 xDS 控制面：一个最小的 ADS（Aggregated Discovery Service）服务端。
// 它做四件事：把 LDS（listener + 路由）和 CDS（集群）推给 Envoy；收 ACK / NACK；
// 按类型记录数据面到底接受了哪一版；收到 NACK 就停止扩散、回退到上一个被接受的版本。
//
// 用 go-control-plane v0.14.0 的 SotW（State-of-the-World，整份全量下发）实现。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	ext_authzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	discoveryv3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	"github.com/envoyproxy/go-control-plane/pkg/cache/types"
	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	"github.com/envoyproxy/go-control-plane/pkg/resource/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
)

var (
	adsPort   = flag.Int("ads-port", 18000, "ADS gRPC 端口")
	adminPort = flag.Int("admin-port", 19000, "控制面自己的 HTTP 管理端口")
	nodeID    = flag.String("node", "gw-1", "Envoy 的 node.id")
)

// ---------- 版本内容 ----------

const backendCluster = "backend"

func backendProto() *clusterv3.Cluster {
	return &clusterv3.Cluster{
		Name:                 backendCluster,
		ClusterDiscoveryType: &clusterv3.Cluster_Type{Type: clusterv3.Cluster_STRICT_DNS},
		ConnectTimeout:       durationpb.New(2 * time.Second),
		LoadAssignment: &endpointv3.ClusterLoadAssignment{
			ClusterName: backendCluster,
			Endpoints: []*endpointv3.LocalityLbEndpoints{{
				LbEndpoints: []*endpointv3.LbEndpoint{{
					HostIdentifier: &endpointv3.LbEndpoint_Endpoint{
						Endpoint: &endpointv3.Endpoint{Address: socketAddr("backend", 8080)},
					},
				}},
			}},
		},
	}
}

// 坏集群 v3bad：名字为空。Envoy 的 proto 校验会拦下来（name 必填），整份 CDS 被拒。
// 不是「配置写错了没人管」，而是「控制面把坏东西推出去了，数据面挡住了它」。
func badClusterProto() *clusterv3.Cluster {
	c := backendProto()
	c.Name = ""
	c.LoadAssignment.ClusterName = ""
	return c
}

func socketAddr(host string, port uint32) *corev3.Address {
	return &corev3.Address{Address: &corev3.Address_SocketAddress{
		SocketAddress: &corev3.SocketAddress{
			Address:       host,
			PortSpecifier: &corev3.SocketAddress_PortValue{PortValue: port},
		},
	}}
}

func routeTo(path, cluster string) *routev3.Route {
	return &routev3.Route{
		// 精确匹配而不是前缀匹配：这样「v1 没有 /api/v2」能在 curl 的 404 上看出来
		Match: &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: path}},
		Action: &routev3.Route_Route{
			Route: &routev3.RouteAction{ClusterSpecifier: &routev3.RouteAction_Cluster{Cluster: cluster}},
		},
	}
}

// version 是一份完整快照：路由 + 集群 + 是否挂 ext_authz。
type version struct {
	name     string
	routes   []string
	authz    bool   // 挂上 ext_authz：每请求一次外部授权 RPC
	badCDS   bool   // 故意塞一个非法集群，用来触发 NACK
	ghostRef bool   // 路由指向一个不存在的集群：Envoy 在 LDS 阶段就拒绝
	rewrite  string // 把路径改写到后端一个不存在的位置：配置完全合法，请求 404
}

var versions = map[string]version{
	"v1":      {name: "v1", routes: []string{"/api/ok"}},
	"v2":      {name: "v2", routes: []string{"/api/ok", "/api/v2"}},
	"v3bad":   {name: "v3bad", routes: []string{"/api/ok", "/api/v2"}, badCDS: true},
	"v4good":  {name: "v4good", routes: []string{"/api/ok", "/api/v2", "/api/v4"}},
	"v5ghost": {name: "v5ghost", routes: []string{"/api/ok", "/api/ghost"}, ghostRef: true},
	"v6authz": {name: "v6authz", routes: []string{"/api/ok"}, authz: true},
	"v7wrong": {name: "v7wrong", routes: []string{"/api/ok"}, rewrite: "/api/missing"},
}

func buildSnapshot(v version) (*cachev3.Snapshot, error) {
	clusters := []types.Resource{backendProto()}
	if v.badCDS {
		clusters = append(clusters, badClusterProto())
	}
	if v.authz {
		a := backendProto()
		a.Name = "authz"
		a.LoadAssignment.ClusterName = "authz"
		// ext_authz 走 gRPC，上游必须是 HTTP/2；漏了这句，每请求都变成 403（fail-closed）
		a.Http2ProtocolOptions = &corev3.Http2ProtocolOptions{}
		a.LoadAssignment.Endpoints[0].LbEndpoints[0].HostIdentifier = &endpointv3.LbEndpoint_Endpoint{
			Endpoint: &endpointv3.Endpoint{Address: socketAddr("controlplane", 18000)},
		}
		clusters = append(clusters, a)
	}

	routes := make([]*routev3.Route, 0, len(v.routes))
	for _, p := range v.routes {
		target := backendCluster
		if v.ghostRef && p == "/api/ghost" {
			target = "ghost" // 这个集群从没下发过
		}
		r := routeTo(p, target)
		if v.rewrite != "" {
			r.GetRoute().PrefixRewrite = v.rewrite
		}
		routes = append(routes, r)
	}

	manager := &hcmv3.HttpConnectionManager{
		StatPrefix: "ingress_http",
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{
			RouteConfig: &routev3.RouteConfiguration{
				Name: "local_route",
				VirtualHosts: []*routev3.VirtualHost{{
					Name: "gw", Domains: []string{"*"}, Routes: routes,
				}},
			},
		},
	}
	routerCfg, _ := anypb.New(&routerv3.Router{})
	if v.authz {
		authzCfg, _ := anypb.New(&ext_authzv3.ExtAuthz{
			Services: &ext_authzv3.ExtAuthz_GrpcService{
				GrpcService: &corev3.GrpcService{
					TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
						EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{ClusterName: "authz"},
					},
				},
			},
		})
		manager.HttpFilters = []*hcmv3.HttpFilter{
			{Name: "envoy.filters.http.ext_authz", ConfigType: &hcmv3.HttpFilter_TypedConfig{TypedConfig: authzCfg}},
			{Name: "envoy.filters.http.router", ConfigType: &hcmv3.HttpFilter_TypedConfig{TypedConfig: routerCfg}},
		}
	} else {
		manager.HttpFilters = []*hcmv3.HttpFilter{
			{Name: "envoy.filters.http.router", ConfigType: &hcmv3.HttpFilter_TypedConfig{TypedConfig: routerCfg}},
		}
	}

	hcmAny, err := anypb.New(manager)
	if err != nil {
		return nil, err
	}

	lis := &listenerv3.Listener{
		Name:    "ingress",
		Address: socketAddr("0.0.0.0", 10000),
		FilterChains: []*listenerv3.FilterChain{{
			Filters: []*listenerv3.Filter{{
				Name:       "envoy.filters.network.http_connection_manager",
				ConfigType: &listenerv3.Filter_TypedConfig{TypedConfig: hcmAny},
			}},
		}},
	}

	return cachev3.NewSnapshot(v.name, map[resource.Type][]types.Resource{
		resource.ClusterType:  clusters,
		resource.ListenerType: {lis},
	})
}

// ---------- 状态：谁推了、谁接受了、谁拒了 ----------

type state struct {
	mu       sync.Mutex
	snap     cachev3.SnapshotCache
	produced string // 最新一次推送的版本
	lastGood string // 最后一次「推出去且在观察窗口内没被拒」的版本
	rejected string // 被 NACK 的版本
	lastErr  string
	acked    map[string]string // 按类型记（listener / cluster）：xDS 的 ACK 是按类型算的，不是整份配置
	acks     int
	nacks    int
	nacked   map[string]bool // 同一个版本只处理第一次 NACK，否则 Envoy 会把它刷成风暴
}

func (s *state) push(v version) error {
	snap, err := buildSnapshot(v)
	if err != nil {
		return err
	}
	if err := s.snap.SetSnapshot(context.Background(), *nodeID, snap); err != nil {
		return err
	}
	s.mu.Lock()
	s.produced = v.name
	s.mu.Unlock()

	log.Printf("[PUSH] 推送 %s（路由 %d 条，集群 %d 个）", v.name, len(v.routes), len(snap.GetResources(resource.ClusterType)))

	// 观察窗口：800ms 内没有被拒，才算这一版真生效。真实控制面会等所有实例 ACK 再宣布成功。
	go func() {
		time.Sleep(800 * time.Millisecond)
		s.mu.Lock()
		// 只有「这一版还是最新推送」时才算生效：否则连续推送时，早一版的窗口会把新版本覆盖掉
		if !s.nacked[v.name] && s.produced == v.name {
			s.lastGood = v.name
			log.Printf("[OK] %s 在 800ms 内未被拒，生效版本 = %s", v.name, v.name)
		}
		s.mu.Unlock()
	}()
	return nil
}

func (s *state) onRequest(_ int64, req *discoveryv3.DiscoveryRequest) error {
	typ := shortType(req.TypeUrl)

	if req.ErrorDetail == nil {
		// 首次订阅时 nonce 是空的：这不是「接受了某个版本」，只是刚连上来要一份快照
		if req.ResponseNonce == "" {
			return nil
		}
		s.mu.Lock()
		s.acks++
		s.acked[typ] = req.VersionInfo
		if req.VersionInfo == s.produced {
			s.lastErr = "" // 新版本被接受了，上一版的报错不再代表现状
		}
		good := req.VersionInfo
		s.mu.Unlock()
		log.Printf("[ACK] %s 接受 %s", typ, good)
		return nil
	}

	s.mu.Lock()
	if s.nacked[s.produced] {
		s.mu.Unlock()
		return nil
	}
	s.nacked[s.produced] = true
	s.nacks++
	s.rejected = s.produced
	s.lastErr = firstLine(req.ErrorDetail.Message)
	back := s.lastGood
	s.mu.Unlock()

	log.Printf("[NACK] %s 拒了 %s：%s", typ, s.produced, firstLine(req.ErrorDetail.Message))

	// 停止扩散：把缓存退回上一个被接受的版本。真实控制面会按 NACK 比例决策，
	// 这里是单实例演练，一个 NACK 就回退。
	if back != "" {
		go func() {
			time.Sleep(50 * time.Millisecond)
			if snap, err := buildSnapshot(versions[back]); err == nil {
				_ = s.snap.SetSnapshot(context.Background(), *nodeID, snap)
				log.Printf("[REVERT] 已停止扩散，生效版本回到 %s", back)
			}
		}()
	}
	return nil
}

func shortType(url string) string {
	switch {
	case strings.HasSuffix(url, ".Cluster"):
		return "cluster"
	case strings.HasSuffix(url, ".Listener"):
		return "listener"
	default:
		return url
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}

// ---------- ext_authz：每请求一次的授权 RPC ----------

type authzServer struct {
	authv3.UnimplementedAuthorizationServer
	mu    sync.Mutex
	calls int64
}

func (a *authzServer) Check(_ context.Context, _ *authv3.CheckRequest) (*authv3.CheckResponse, error) {
	a.mu.Lock()
	a.calls++
	a.mu.Unlock()
	return &authv3.CheckResponse{Status: &status.Status{Code: int32(codes.OK)}}, nil
}

func main() {
	flag.Parse()
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	s := &state{acked: map[string]string{}, nacked: map[string]bool{}}
	s.snap = cachev3.NewSnapshotCache(false, cachev3.IDHash{}, nil)

	srv := serverv3.NewServer(context.Background(), s.snap, serverv3.CallbackFuncs{
		StreamRequestFunc: s.onRequest,
		StreamOpenFunc: func(_ context.Context, _ int64, typ string) error {
			log.Printf("[STREAM] Envoy 建立订阅：%s", shortType(typ))
			return nil
		},
	})

	grpcSrv := grpc.NewServer()
	discoveryv3.RegisterAggregatedDiscoveryServiceServer(grpcSrv, srv)

	authz := &authzServer{}
	authv3.RegisterAuthorizationServer(grpcSrv, authz)

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *adsPort))
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		log.Printf("ADS + ext_authz 共用 gRPC 监听 :%d", *adsPort)
		if err := grpcSrv.Serve(ln); err != nil {
			log.Fatal(err)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/push", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("v")
		v, ok := versions[name]
		if !ok {
			http.Error(w, "unknown version "+name, 400)
			return
		}
		_ = s.push(v)
		fmt.Fprintf(w, "pushed %s\n", name)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		authz.mu.Lock()
		calls := authz.calls
		authz.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{
			"produced":    s.produced,
			"last_good":   s.lastGood,
			"acked":       s.acked,
			"rejected":    s.rejected,
			"last_error":  s.lastErr,
			"nacks":       s.nacks,
			"authz_calls": calls,
		})
	})

	log.Printf("管理接口 :%d（/push?v=v1、/state）", *adminPort)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", *adminPort), mux); err != nil {
		log.Fatal(err)
	}
}
