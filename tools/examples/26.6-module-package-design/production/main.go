// 生产版：用 go list -e -json ./... 读真实模块的 import 图，按 rules.json 检查包边界。
// 只依赖 Go 标准库；先 go build 再跑二进制，才能看到真实退出码（go run 会包装成 1）。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type rule struct {
	Name   string   `json:"name"`
	Prefix string   `json:"prefix"`
	Deny   []string `json:"deny"`
}
type rules struct {
	Scopes []rule `json:"scopes"`
}
type listed struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
	Standard   bool     `json:"Standard"`
}
type violation struct{ key, name, from, to string }

func loadRules(path string) (rules, error) {
	var r rules
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	return r, err
}

func list(module string) ([]listed, error) {
	cmd := exec.Command("go", "list", "-e", "-json", "./...")
	cmd.Dir = module
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	_ = cmd.Run() // -e 下即使包有加载错误也照样输出 JSON
	dec := json.NewDecoder(&out)
	var pkgs []listed
	for dec.More() {
		var p listed
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		if !p.Standard && p.ImportPath != "" {
			pkgs = append(pkgs, p)
		}
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("go list 未返回非标准包")
	}
	return pkgs, nil
}

func cycles(pkgs []listed) []violation {
	set := map[string]bool{}
	adj := map[string][]string{}
	for _, p := range pkgs {
		set[p.ImportPath] = true
	}
	for _, p := range pkgs {
		for _, imp := range p.Imports {
			if set[imp] && imp != p.ImportPath {
				adj[p.ImportPath] = append(adj[p.ImportPath], imp)
			}
		}
	}
	paths := make([]string, 0, len(adj))
	for k := range adj {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	for k := range adj {
		sort.Strings(adj[k])
	}
	color := map[string]int{}
	stack := []string{}
	var found []violation
	var walk func(string)
	walk = func(v string) {
		color[v] = 1
		stack = append(stack, v)
		for _, w := range adj[v] {
			if color[w] == 1 {
				i := 0
				for i < len(stack) && stack[i] != w {
					i++
				}
				chain := append(append([]string{}, stack[i:]...), w)
				found = append(found, violation{"cycle: " + strings.Join(chain, " -> "), "no-cycle", chain[0], w})
			} else if color[w] == 0 {
				walk(w)
			}
		}
		stack = stack[:len(stack)-1]
		color[v] = 2
	}
	for _, p := range paths {
		if color[p] == 0 {
			walk(p)
		}
	}
	return found
}

func main() {
	module := flag.String("module", "", "被检查的 Go module 目录")
	rulePath := flag.String("rules", "", "规则 JSON")
	basePath := flag.String("baseline", "", "已知违规基线 JSON（可退开关）")
	dry := flag.Bool("dry-run", false, "只打印不失败")
	flag.Parse()
	r, err := loadRules(*rulePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rules:", err)
		os.Exit(2)
	}
	if *module == "" {
		fmt.Fprintln(os.Stderr, "module: 必须给出目录")
		os.Exit(2)
	}
	abs, err := filepath.Abs(*module)
	if err != nil {
		fmt.Fprintln(os.Stderr, "module:", err)
		os.Exit(2)
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		fmt.Fprintln(os.Stderr, "module: 不是目录:", abs)
		os.Exit(2)
	}
	pkgs, err := list(abs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "go list:", err)
		os.Exit(2)
	}
	var vs []violation
	seen := map[string]bool{}
	for _, p := range pkgs {
		for _, imp := range p.Imports {
			for _, s := range r.Scopes {
				if !strings.HasPrefix(p.ImportPath, s.Prefix) {
					continue
				}
				for _, deny := range s.Deny {
					if strings.HasPrefix(imp, deny) {
						k := p.ImportPath + " -> " + imp
						if !seen[k] {
							seen[k] = true
							vs = append(vs, violation{k, s.Name, p.ImportPath, imp})
						}
					}
				}
			}
		}
	}
	for _, c := range cycles(pkgs) {
		if !seen[c.key] {
			seen[c.key] = true
			vs = append(vs, c)
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].key < vs[j].key })
	allowed := map[string]bool{}
	if *basePath != "" {
		var keys []string
		b, err := os.ReadFile(*basePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "baseline:", err)
			os.Exit(2)
		}
		if err := json.Unmarshal(b, &keys); err != nil {
			fmt.Fprintln(os.Stderr, "baseline:", err)
			os.Exit(2)
		}
		for _, k := range keys {
			allowed[k] = true
		}
	}
	left := 0
	for _, v := range vs {
		if allowed[v.key] {
			if v.name == "no-cycle" {
				fmt.Printf("基线豁免 [%s] %s\n", v.name, v.key)
			} else {
				fmt.Printf("基线豁免 [%s] %s -> %s\n", v.name, v.from, v.to)
			}
			continue
		}
		left++
		if v.name == "no-cycle" {
			fmt.Printf("[%s] %s\n", v.name, v.key)
		} else {
			fmt.Printf("[%s] %s -> %s\n", v.name, v.from, v.to)
		}
	}
	prefix := ""
	if *dry {
		prefix = "DRY-RUN "
	}
	if left == 0 {
		fmt.Printf("%sOK：0 处违规（共扫描 %d 个非标准包）\n", prefix, len(pkgs))
		return
	}
	fmt.Printf("%s违规 %d 处\n", prefix, left)
	if !*dry {
		os.Exit(1)
	}
}
