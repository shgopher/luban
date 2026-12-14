// 原理版：把「模块依赖」看成一张有向图，用三条规则扫描它。
// 不读真实源码、不装任何组件；输入是创作者给定的边表，输出可手算。
package main

import (
	"fmt"
	"sort"
	"strings"
)

// edge: 从 who 导入到 what（what 为完整包路径）
type edge struct{ who, what string }

// module 取路径的第一段作为模块名：user/internal/secret 与 user/api 同属 user 模块。
// 真实工程里把整条 import 路径按模块前缀映射即可，原理版用第一段代替映射表。
func module(pkg string) string {
	return strings.Split(pkg, "/")[0]
}

func main() {
	// 修复前：4 模块示例工程 order / user / payment / common 的真实导入关系
	bad := []edge{
		{"order/domain", "user/internal/secret"}, // 跨模块读内部实现
		{"order/domain", "payment/api"},
		{"payment/api", "order/api"}, // 与上一行构成环
		{"user/api", "user/internal/secret"},
	}
	// 修复后：order 改走 user/api；payment 不再回调 order
	good := []edge{
		{"order/domain", "user/api"},
		{"order/domain", "payment/api"},
		{"payment/api", "common/money"},
		{"user/api", "user/internal/secret"},
	}

	for _, item := range []struct {
		name  string
		edges []edge
	}{{"修复前", bad}, {"修复后", good}} {
		name, edges := item.name, item.edges
		var cross []string
		fan := map[string]int{}
		mg := map[string]map[string]bool{} // 模块级依赖图
		for _, e := range edges {
			mw, mh := module(e.who), module(e.what)
			mhi := strings.Contains(e.what, "/internal/")
			if mhi && mw != mh {
				cross = append(cross, fmt.Sprintf("%s -> %s", e.who, e.what))
			}
			fan[e.what]++
			if mg[mw] == nil {
				mg[mw] = map[string]bool{}
			}
			mg[mw][mh] = true
		}
		var cycles []string
		mods := []string{}
		for m := range mg {
			mods = append(mods, m)
		}
		sort.Strings(mods)
		for _, a := range mods {
			for _, b := range mods {
				if a < b && mg[a][b] && mg[b][a] {
					cycles = append(cycles, a+" <-> "+b)
				}
			}
		}
		keys := make([]string, 0, len(fan))
		for k := range fan {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		top, topN := "", 0
		for _, k := range keys {
			if fan[k] > topN {
				top, topN = k, fan[k]
			}
		}
		fmt.Printf("=== %s ===\n", name)
		fmt.Printf("① 跨模块 internal 依赖: %d 处 %v\n", len(cross), cross)
		fmt.Printf("② 模块级循环: %d 对 %v\n", len(cycles), cycles)
		fmt.Printf("③ 最高扇入: %s 被 %d 个包依赖\n", top, topN)
	}
}
