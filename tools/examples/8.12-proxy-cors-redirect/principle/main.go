package main

import (
	"fmt"
	"strings"
)

// 从右往左跳过 trusted 跳自己控制的代理，取下一段作为真实客户端。
func clientIP(xff string, trusted int) string {
	parts := strings.Split(xff, ",")
	if len(parts) <= trusted {
		return "(没有可信任的下一段)"
	}
	return strings.TrimSpace(parts[len(parts)-1-trusted])
}

// 浏览器按响应头决定放不放行；Cred 表示请求带 cookie / HTTP auth。
func browserCORS(origin, allowed string, wildcard, cred bool) string {
	if cred && wildcard {
		return "拒绝：* 不能和 Allow-Credentials: true 共存"
	}
	if origin != allowed {
		return "拒绝：Origin 不在白名单"
	}
	if cred {
		return "放行：ACAO=" + allowed + "，ACAC=true"
	}
	return "放行：ACAO=" + allowed
}

func main() {
	// 攻击者自带第一段；CDN 追加 1.2.3.4；LB 追加 203.0.113.9。
	xff := "8.8.8.8, 1.2.3.4, 203.0.113.9"
	fmt.Println("XFF 原始 =", xff)
	fmt.Println("取第一段（错） =", strings.TrimSpace(strings.Split(xff, ",")[0]))
	fmt.Println("信 1 跳 → 真实客户端 =", clientIP(xff, 1))
	fmt.Println("信 2 跳 → 真实客户端 =", clientIP(xff, 2))

	fmt.Println("CORS 白名单 + 凭证 =", browserCORS("https://app.example.test", "https://app.example.test", false, true))
	fmt.Println("CORS 反射 + 凭证 =", browserCORS("https://evil.test", "https://evil.test", false, true))
	fmt.Println("CORS 通配 + 凭证 =", browserCORS("https://app.example.test", "*", true, true))

	methods := map[int]string{301: "GET", 302: "GET", 303: "GET", 307: "POST", 308: "POST"}
	for _, code := range []int{301, 302, 303, 307, 308} {
		fmt.Printf("POST 经 %d → 落地方法 %s\n", code, methods[code])
	}
}
