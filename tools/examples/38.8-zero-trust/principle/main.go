package main

import "fmt"

type request struct {
	user          string
	network       string // corp 表示公司网，public 表示公网
	deviceHealthy bool
	tokenAgeMin   int
}

// allow 把零信任的四道条件写成一次布尔求值。
// 四道条件全为真才放行：这就是「默认拒绝」。
func allow(r request) bool {
	return r.user == "lin" &&
		r.network == "corp" &&
		r.deviceHealthy &&
		r.tokenAgeMin <= 15
}

func main() {
	cases := []struct {
		name string
		req  request
	}{
		{"公司网+健康设备+5分钟令牌", request{"lin", "corp", true, 5}},
		{"公司网+设备不健康+5分钟令牌", request{"lin", "corp", false, 5}},
		{"公司网+健康设备+30分钟令牌", request{"lin", "corp", true, 30}},
		{"公网+健康设备+5分钟令牌", request{"lin", "public", true, 5}},
	}
	for _, c := range cases {
		fmt.Printf("%-28s user=%s net=%s healthy=%-5t age=%2d → allow=%t\n",
			c.name, c.req.user, c.req.network, c.req.deviceHealthy, c.req.tokenAgeMin, allow(c.req))
	}

	// 暴露窗口是模型：假设每天 1000 个令牌被偷，窗口 = 泄露数 × TTL。
	fmt.Println("模型假设：每天 1000 个令牌被偷；暴露窗口 = 1000 × TTL")
	for _, ttl := range []int{60, 15, 5} {
		fmt.Printf("  TTL %2d 分钟 → 每天 %6d 令牌·分钟\n", ttl, 1000*ttl)
	}
}
