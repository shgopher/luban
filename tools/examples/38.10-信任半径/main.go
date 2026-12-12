package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// 供应链的"信任半径"：你在 package.json 里只声明了 10 个包，
// 但构建时会解析出全部传递依赖——它们每一个都能在你的 CI 里执行安装脚本。
type entry struct {
	keys    []string
	version string
	deps    map[string]string // 包名 → 版本范围
}

func main() {
	lockPath, pkgPath := os.Args[1], os.Args[2]
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		panic(err)
	}

	// 一、解析 yarn.lock（v1 格式：块之间空行，块头是 "name@range, name@range:"）
	var entries []*entry
	var cur *entry
	inDeps := false
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			cur = nil
			continue
		}
		if !strings.HasPrefix(line, " ") {
			cur = &entry{deps: map[string]string{}}
			header := strings.TrimSuffix(line, ":")
			for _, k := range strings.Split(header, ", ") {
				cur.keys = append(cur.keys, strings.Trim(k, `"`))
			}
			entries = append(entries, cur)
			inDeps = false
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "dependencies:" || trimmed == "optionalDependencies:" {
			inDeps = true
			continue
		}
		if inDeps && strings.HasPrefix(line, "    ") {
			parts := strings.SplitN(strings.Trim(trimmed, `"`), " ", 2)
			if len(parts) == 2 {
				cur.deps[parts[0]] = strings.TrimSpace(strings.Trim(parts[1], `"`))
			}
			continue
		}
		if strings.HasPrefix(trimmed, "version ") {
			cur.version = strings.Trim(strings.TrimPrefix(trimmed, "version "), `"`)
		}
		inDeps = false
	}

	byKey := map[string]*entry{}
	names := map[string][]string{} // 包名 → 出现的版本
	for _, e := range entries {
		for _, k := range e.keys {
			byKey[k] = e
		}
		name := e.keys[0]
		if i := strings.LastIndex(name, "@"); i > 0 {
			name = name[:i]
		}
		names[name] = append(names[name], e.version)
	}

	// 二、从 package.json 的直接依赖出发做 BFS
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	rawPkg, err := os.ReadFile(pkgPath)
	if err != nil {
		panic(err)
	}
	_ = json.Unmarshal(rawPkg, &pkg)
	direct := map[string]string{}
	for k, v := range pkg.Dependencies {
		direct[k] = v
	}
	for k, v := range pkg.DevDependencies {
		direct[k] = v
	}

	depth := map[*entry]int{}
	var queue []*entry
	for name, rng := range direct {
		if e, ok := byKey[name+"@"+rng]; ok {
			if _, seen := depth[e]; !seen {
				depth[e] = 1
				queue = append(queue, e)
			}
		} else {
			fmt.Printf("  ⚠ 直接依赖 %s@%s 在 lock 里找不到精确条目\n", name, rng)
		}
	}
	for len(queue) > 0 {
		e := queue[0]
		queue = queue[1:]
		for name, rng := range e.deps {
			ne, ok := byKey[name+"@"+rng]
			if !ok {
				continue
			}
			if _, seen := depth[ne]; !seen {
				depth[ne] = depth[e] + 1
				queue = append(queue, ne)
			}
		}
	}

	dist := map[int]int{}
	reachNames := map[string]bool{}
	maxDepth := 0
	for e, d := range depth {
		dist[d]++
		maxDepth = max(maxDepth, d)
		for _, k := range e.keys {
			if i := strings.LastIndex(k, "@"); i > 0 {
				reachNames[k[:i]] = true
			}
		}
	}

	fmt.Println("【一】规模：声明的 vs 实际会被拉进来的")
	fmt.Printf("package.json 直接声明   %d 个（含 devDependencies）\n", len(direct))
	fmt.Printf("lock 里的条目           %d 个（去重后的 name@range）\n", len(entries))
	fmt.Printf("可达的唯一包名         %d 个 → 传递依赖 %d 个\n", len(reachNames), len(reachNames)-len(direct))
	fmt.Printf("信任半径               %.1f 个包 / 每个直接依赖\n", float64(len(reachNames))/float64(len(direct)))

	fmt.Println("\n【二】深度分布：你在哪一层之后就没看过它的代码")
	fmt.Printf("%-8s %8s\n", "层数", "包数")
	for d := 1; d <= maxDepth; d++ {
		fmt.Printf("%-8d %8d\n", d, dist[d])
	}
	deep := 0
	for d, n := range dist {
		if d >= 5 {
			deep += n
		}
	}
	fmt.Printf("≥5 层的包            %d 个（占可达 %.1f%%）\n", deep, float64(deep)/float64(len(depth))*100)

	fmt.Println("\n【三】同一包的多个版本共存（升级/清理时最容易漏的地方）")
	type nv struct {
		name string
		vers []string
	}
	var multi []nv
	for name, vers := range names {
		if len(vers) > 1 {
			multi = append(multi, nv{name, vers})
		}
	}
	sort.Slice(multi, func(i, j int) bool {
		if len(multi[i].vers) != len(multi[j].vers) {
			return len(multi[i].vers) > len(multi[j].vers)
		}
		return multi[i].name < multi[j].name // 同数量时按名字排，输出才可复现
	})
	fmt.Printf("多版本共存的包 %d 个 / 唯一包名 %d 个\n", len(multi), len(names))
	show := 5
	for i, m := range multi {
		if i >= show {
			break
		}
		fmt.Printf("  %-24s %d 个版本：%s\n", m.name, len(m.vers), strings.Join(m.vers, " / "))
	}

	fmt.Println("\n【四】lock 里存在、但依赖图到不了的条目（死条目 / optional 未装）")
	fmt.Printf("不可达条目 %d 个（占 lock %.1f%%）\n", len(entries)-len(depth), float64(len(entries)-len(depth))/float64(len(entries))*100)
}
