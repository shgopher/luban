package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type snapshot struct {
	Artifact string            `json:"artifact"`
	Chart    string            `json:"chart"`
	Schema   int               `json:"schema"`
	Config   map[string]string `json:"config"`
	Deps     map[string]string `json:"deps"`
}

type finding struct {
	Level  string
	Item   string
	Detail string
}

func short(d string) string {
	if len(d) > 14 {
		return d[:14]
	}
	return d
}

func major(v string) string {
	if i := strings.Index(v, "."); i > 0 {
		return v[:i]
	}
	return v
}

// 只有这些 key 的值允许按环境不同；地址天然不同，池大小和日志级别是规模差异。
func allowed(k string) bool {
	return k == "db.pool" || k == "log.level" ||
		strings.HasSuffix(k, ".host") || strings.HasSuffix(k, ".addr")
}

func union(a, b map[string]string) []string {
	set := map[string]bool{}
	for k := range a {
		set[k] = true
	}
	for k := range b {
		set[k] = true
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func diff(staging, prod snapshot) []finding {
	var fs []finding
	add := func(level, item, detail string) {
		fs = append(fs, finding{level, item, detail})
	}

	if staging.Artifact != prod.Artifact {
		add("FATAL", "artifact", fmt.Sprintf("staging=%s prod=%s（不是同一份字节）", short(staging.Artifact), short(prod.Artifact)))
	}
	if staging.Schema != prod.Schema {
		add("FATAL", "schema", fmt.Sprintf("staging=%d prod=%d（迁移版本不同）", staging.Schema, prod.Schema))
	}
	if staging.Chart != prod.Chart {
		add("WARN", "chart", fmt.Sprintf("staging=%s prod=%s（编排模板不同）", staging.Chart, prod.Chart))
	}
	for _, k := range union(staging.Deps, prod.Deps) {
		sv, sok := staging.Deps[k]
		pv, pok := prod.Deps[k]
		switch {
		case !sok || !pok:
			add("FATAL", "dep."+k, "只在一个环境里声明")
		case major(sv) != major(pv):
			add("FATAL", "dep."+k, fmt.Sprintf("staging=%s prod=%s（大版本不同）", sv, pv))
		case sv != pv:
			add("WARN", "dep."+k, fmt.Sprintf("staging=%s prod=%s（小版本不同）", sv, pv))
		}
	}
	for _, k := range union(staging.Config, prod.Config) {
		sv, sok := staging.Config[k]
		pv, pok := prod.Config[k]
		switch {
		case !sok:
			add("WARN", "config."+k, "staging 缺失，将走默认值："+pv)
		case !pok:
			add("WARN", "config."+k, "只在 staging 存在："+sv)
		case sv != pv && !allowed(k):
			add("WARN", "config."+k, fmt.Sprintf("staging=%s prod=%s（不在允许差异白名单）", sv, pv))
		}
	}
	return fs
}

func load(path string) snapshot {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取快照失败：", err)
		os.Exit(1)
	}
	var s snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		fmt.Fprintln(os.Stderr, "快照格式错误：", err)
		os.Exit(1)
	}
	return s
}

func main() {
	stagingPath := flag.String("staging", "staging.json", "staging 快照")
	prodPath := flag.String("prod", "prod.json", "prod 快照")
	reportOnly := flag.Bool("report-only", false, "只报告不阻断")
	flag.Parse()

	staging, prod := load(*stagingPath), load(*prodPath)
	fs := diff(staging, prod)
	fmt.Println("环境一致性检查：staging vs prod（基准 prod）")
	fmt.Printf("%-6s %-24s %s\n", "LEVEL", "CHECK", "DETAIL")
	fatal, warn := 0, 0
	for _, f := range fs {
		fmt.Printf("%-6s %-24s %s\n", f.Level, f.Item, f.Detail)
		if f.Level == "FATAL" {
			fatal++
		} else {
			warn++
		}
	}
	checks := 3 + len(union(staging.Deps, prod.Deps)) + len(union(staging.Config, prod.Config))
	fmt.Printf("\n合计：%d 项检查，FATAL %d，WARN %d\n", checks, fatal, warn)
	if fatal > 0 {
		fmt.Println("结论：不一致，禁止发布；先对齐 artifact 与 schema")
		if !*reportOnly {
			os.Exit(1)
		}
		fmt.Println("报告模式：本次不阻断发布")
		return
	}
	fmt.Println("结论：结构一致，允许发布")
}
