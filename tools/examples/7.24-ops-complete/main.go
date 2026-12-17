package main

import (
	"fmt"
	"strings"
)

// Gateway API 的选择逻辑：host 和 path 同时命中第一条 HTTPRoute，就交给它的 backendRef。
type route struct {
	name, host, pathPrefix, backend string
}

func pickBackend(routes []route, host, path string) (string, string) {
	best := -1
	for i, r := range routes {
		hostOK := r.host == "" || r.host == host
		pathOK := strings.HasPrefix(path, r.pathPrefix)
		if hostOK && pathOK && (best < 0 || len(r.pathPrefix) > len(routes[best].pathPrefix)) {
			best = i // 多条命中时，路径前缀更长的那条赢
		}
	}
	if best >= 0 {
		return routes[best].backend, "命中 HTTPRoute " + routes[best].name
	}
	return "404", "没有 HTTPRoute 同时匹配 host 与 path，网关返回 404"
}

// 审计策略是「第一条命中的规则说话」（first matching rule wins）。
type auditRule struct {
	level     string
	verbs     []string
	resources []string
}

func has(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func auditLevel(rules []auditRule, verb, resource string) string {
	for _, r := range rules {
		if has(r.verbs, verb) && has(r.resources, resource) {
			return r.level
		}
	}
	return "Metadata" // 没命中任何写规则时，默认只记元数据
}

func main() {
	routes := []route{
		{name: "web-route", host: "demo.luban.local", pathPrefix: "/", backend: "web:80"},
		{name: "api-route", host: "demo.luban.local", pathPrefix: "/api", backend: "api:8080"},
	}
	fmt.Println("—— Gateway API：按 host + path 选后端 ——")
	for _, q := range [][2]string{
		{"demo.luban.local", "/"},
		{"demo.luban.local", "/api/orders"},
		{"other.luban.local", "/"},
	} {
		backend, why := pickBackend(routes, q[0], q[1])
		fmt.Printf("Host=%-16s Path=%-12s -> %-8s (%s)\n", q[0], q[1], backend, why)
	}

	fmt.Println("—— API 审计：同一条规则顺序不同，落盘级别就不同 ——")
	bad := []auditRule{
		{level: "RequestResponse", verbs: []string{"create", "update", "patch", "delete"}, resources: []string{"secrets", "pods/exec"}},
		{level: "Request", verbs: []string{"create", "update", "patch", "delete"}, resources: []string{"pods", "configmaps", "services"}},
	}
	fixed := []auditRule{
		{level: "Metadata", verbs: []string{"create", "update", "patch", "delete"}, resources: []string{"secrets"}},
		{level: "Request", verbs: []string{"create", "update", "patch", "delete"}, resources: []string{"configmaps", "services"}},
		{level: "RequestResponse", verbs: []string{"create"}, resources: []string{"pods/exec"}},
	}
	for _, q := range [][2]string{
		{"create", "secrets"},
		{"create", "configmaps"},
		{"get", "configmaps"},
		{"create", "pods/exec"},
	} {
		fmt.Printf("verb=%-6s resource=%-10s 旧策略=%-15s 修后=%-15s\n",
			q[0], q[1], auditLevel(bad, q[0], q[1]), auditLevel(fixed, q[0], q[1]))
	}
	fmt.Println("提醒：RequestResponse 会把 Secret 的 requestObject.data 写进日志；敏感值用 base64 存，不是加密。")
}
