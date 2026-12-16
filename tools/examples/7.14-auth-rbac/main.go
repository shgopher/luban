// 7.14 原理版：RBAC 规则匹配的最小实现（不依赖 K8s，go run 即可跑）
// 回答一个问题：给定一条 Role 规则和一次请求，allow 还是 deny？
// 它模拟 kube-apiserver 授权阶段的一个判断：动词匹配 + 资源匹配 + 名字收窄。
package main

import (
	"fmt"
	"strings"
)

// Rule 对应 Role.rules 里的一条：能对 apiGroups 里的 resources 做 verbs，
// 且当 resourceNames 非空时，只放行名单里的对象名。
type Rule struct {
	APIGroups     []string
	Resources     []string
	ResourceNames []string // 空 = 不限名字
	Verbs         []string
}

// Request 是一次 API 请求的四要素：verb、apiGroup、resource、对象名。
// list 请求的对象名恒为空——这正是 resourceNames 对 list 不生效的原因。
type Request struct {
	Verb, Group, Resource, Name string
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// allows 判一条规则是否放行一次请求，三个条件必须同时成立。
func allows(r Rule, q Request) bool {
	if !contains(r.Verbs, q.Verb) {
		return false
	}
	if !contains(r.APIGroups, q.Group) {
		return false
	}
	if !contains(r.Resources, q.Resource) {
		return false
	}
	// resourceNames 只按「请求里带的对象名」比对；list 时 Name 为空，永远匹配不上非空名单。
	if len(r.ResourceNames) > 0 && !contains(r.ResourceNames, q.Name) {
		return false
	}
	return true
}

func main() {
	// 这一条规则等价于正文生产版里的 Role cm-reader。
	rule := Rule{
		APIGroups:     []string{""}, // 核心组在 YAML 里写空字符串
		Resources:     []string{"configmaps"},
		ResourceNames: []string{"app-config"},
		Verbs:         []string{"get"}, // 只给 get，没给 list
	}
	requests := []Request{
		{"get", "", "configmaps", "app-config"},   // 放行
		{"get", "", "configmaps", "other-config"}, // 名字不在名单
		{"list", "", "configmaps", ""},            // list 没授权，且名字为空
		{"get", "", "secrets", "db-pass"},         // 资源不在名单
	}
	for _, q := range requests {
		verb := q.Verb
		if verb == "list" {
			verb = "list (kubectl get configmaps)"
		}
		fmt.Printf("%-34s -> %s\n",
			strings.Join([]string{verb, q.Resource + "/" + q.Name}, " "),
			map[bool]string{true: "allow", false: "deny"}[allows(rule, q)])
	}
}
