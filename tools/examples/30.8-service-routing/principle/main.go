// 原理版：用 Go 标准库把「条件路由」的过滤语义跑出来（不依赖任何真实组件）。
// 对应 30.8「条件路由：消费者条件 => 提供者过滤」。
// 跑法：go run main.go       （同一份源码在 macOS arm64 / Linux amd64 输出逐字一致）
package main

import (
	"fmt"
	"path"
	"strings"
)

// node 就是注册中心里的一个节点：一组「属性名 -> 属性值」。
// 真实框架里它可能是 URL、实例元数据；这里用 map 让语义看得见。
type node map[string]string

var providers = []node{
	{"host": "172.22.3.91", "role": "read"},
	{"host": "172.22.3.92", "role": "read"},
	{"host": "172.22.3.94", "role": "read"},
	{"host": "172.22.3.97", "role": "write"},
	{"host": "10.20.153.10", "role": "read"},
}

// match 判断一个属性表达式对某个节点是否为真。
// 支持 "="（等于）/"!="（不等于）和 "*" 通配符，多个值用逗号分隔（任一命中即为真）。
func match(expr string, n node) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	neg := strings.Contains(expr, "!=")
	parts := strings.SplitN(expr, "=", 2)
	key := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(parts[0]), "!"))
	val, ok := n[key]
	if !ok {
		return false
	}
	hit := false
	for _, p := range strings.Split(parts[1], ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if m, _ := path.Match(p, val); m {
			hit = true
			break
		}
	}
	if neg {
		return !hit
	}
	return hit
}

// route 执行一条规则：左侧条件匹配消费者，右侧表达式过滤提供者集合。
// 关键语义：消费者不匹配 -> 不改集合；右侧为空 -> 禁止调用。
func route(rule string, consumer node, provs []node) ([]node, string) {
	halves := strings.SplitN(rule, "=>", 2)
	cond, filt := halves[0], ""
	if len(halves) > 1 {
		filt = halves[1]
	}
	if strings.TrimSpace(cond) != "" && !match(cond, consumer) {
		return provs, "消费端不匹配 -> 不改集合"
	}
	if strings.TrimSpace(filt) == "" {
		return nil, "提供端为空 -> 禁止调用"
	}
	out := []node{}
	for _, p := range provs {
		if match(filt, p) {
			out = append(out, p)
		}
	}
	return out, "按规则过滤"
}

func hosts(ns []node) string {
	if len(ns) == 0 {
		return "空（拒绝）"
	}
	h := make([]string, 0, len(ns))
	for _, n := range ns {
		h = append(h, n["host"])
	}
	return "[" + strings.Join(h, ", ") + "]"
}

type ruleCase struct {
	name, rule string
	consumer   node
}

func main() {
	cases := []ruleCase{
		{"排除坏节点", "host = 172.22.3.10 => host != 172.22.3.91", node{"host": "172.22.3.10"}},
		{"黑名单禁该消费端", "host = 172.22.3.10 =>", node{"host": "172.22.3.10"}},
		{"机房亲和（同网段）", "host = 172.22.3.* => host = 172.22.3.*", node{"host": "172.22.3.10"}},
		{"机房亲和（外网消费端）", "host = 172.22.3.* => host = 172.22.3.*", node{"host": "10.20.153.10"}},
		{"读写分离·读", "method = get*,find*,is* => role = read", node{"host": "172.22.3.10", "method": "getUser"}},
		{"读写分离·写", "method != get*,find*,is* => role = write", node{"host": "10.20.153.10", "method": "createOrder"}},
	}
	fmt.Println("候选提供者（5 个）：", hosts(providers))
	fmt.Println("---")
	for i, c := range cases {
		got, why := route(c.rule, c.consumer, providers)
		fmt.Printf("%d %-22s %s\n", i+1, c.name, c.rule)
		fmt.Printf("  -> %s  [%s]\n", hosts(got), why)
	}
}
