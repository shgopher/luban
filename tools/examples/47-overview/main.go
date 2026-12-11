// 一条请求穿过入口时，每一层看到什么、凭什么下结论。
//
// 跑法：cd tools/examples/47-overview && go run .
// 这段程序只模拟「判断」这一层：没有监听端口、没有真实网络。
// 真实组件（nginx / APISIX / Envoy）怎么配、怎么验，在 47.1–47.8 各自的生产版里。
package main

import (
	"fmt"
	"strings"
)

type identity struct {
	user  string
	scope string
}

type request struct {
	who   string
	token string
	path  string
}

// 代理看得到的只有：源 IP、目标 host/path、连接时长。
// 它不解析 Authorization，所以「你是谁」这件事它根本不知道。
func proxy() string {
	return "放行（只认 IP 和 path，与你是谁无关）"
}

// 网关能验签，所以知道「你是谁、你被授了什么 scope」。
// 但它不查业务表，所以不知道这单订单归谁。
func gateway(token string, tokens map[string]identity) (identity, string) {
	id, ok := tokens[token]
	if !ok {
		return identity{}, "401（缺凭据、或凭据无效、或已过期）"
	}
	return id, "认到 " + id.user + "[" + id.scope + "]"
}

// 服务拿到了身份，还要查归属——这一步需要业务数据，网关没有这份数据。
func service(id identity, path string, owner map[string]string) string {
	orderID := strings.TrimPrefix(path, "/orders/")
	o, ok := owner[orderID]
	if !ok {
		return "404（订单不存在）"
	}
	if o != id.user {
		return "403（订单属于 " + o + "）"
	}
	return "200（本人）"
}

func main() {
	// t_expired 故意不在表里：验签失败与「凭据不识」在网关侧是同一个结局。
	tokens := map[string]identity{"t_alice": {"u_1024", "order:read"}}
	owner := map[string]string{"o_1001": "u_1024", "o_9001": "u_2007"}
	reqs := []request{
		{"alice", "t_alice", "/orders/o_1001"},
		{"alice", "t_alice", "/orders/o_9001"},
		{"无凭据", "", "/orders/o_1001"},
		{"过期凭据", "t_expired", "/orders/o_1001"},
	}

	proxyRows, gatewayRows, serviceRows, success := 0, 0, 0, 0
	for i, r := range reqs {
		fmt.Printf("#%d %s GET %s\n", i+1, r.who, r.path)

		proxyRows++
		fmt.Println("   代理：" + proxy())

		gatewayRows++
		id, gwView := gateway(r.token, tokens)
		if id.user == "" {
			fmt.Println("   网关：" + gwView)
			fmt.Println("   服务：未到达")
			fmt.Println()
			continue
		}
		fmt.Println("   网关：" + gwView + " → 继续转发")

		serviceRows++
		verdict := service(id, r.path, owner)
		if strings.HasPrefix(verdict, "200") {
			success++
		}
		fmt.Println("   服务：" + verdict)
		fmt.Println()
	}

	fmt.Println("同一批请求，三层各留下几行：")
	fmt.Printf("  代理 access log  %d 行\n", proxyRows)
	fmt.Printf("  网关 access log  %d 行（含 2 条 401）\n", gatewayRows)
	fmt.Printf("  服务 access log  %d 行（1×200 + 1×403）\n", serviceRows)
	fmt.Println("调用方视角：")
	fmt.Printf("  「我发了」%d 次\n", len(reqs))
	fmt.Printf("  「我成功」%d 次\n", success)
	fmt.Printf("  账单倍数：%d ÷ %d = %d\n", len(reqs), success, len(reqs)/success)
}
