package main

import (
	"fmt"
	"os"
	"strings"
)

type target struct {
	version   string
	digest    string
	maxSchema int
	config    string
	flags     []string
}

type world struct {
	oldReady   bool
	killSwitch string
	retention  map[string]int // digest → 还能保留几天
	schema     int
	configs    map[string]bool
	flags      map[string]bool
	window     int
}

type result struct{ layer, verdict, detail string }

func check(w world, t target) ([]result, bool) {
	var rs []result
	add := func(layer, verdict, detail string) {
		rs = append(rs, result{layer, verdict, detail})
	}

	if w.oldReady {
		add("流量", "PASS", "旧实例仍在，先把流量摘回旧实例")
	} else {
		add("流量", "FAIL", "旧实例为 0，没有可直接回的目标")
	}
	if w.killSwitch != "" {
		add("功能", "PASS", "kill switch="+w.killSwitch+" 可先秒级关新功能")
	} else {
		add("功能", "WARN", "没有 kill switch，只能退版本")
	}

	if days, ok := w.retention[t.digest]; !ok || days < w.window {
		add("制品", "FAIL", fmt.Sprintf("%s 保留 %d 天 < 窗口 %d 天", t.digest, days, w.window))
	} else {
		add("制品", "PASS", fmt.Sprintf("%s 保留 %d 天 >= 窗口 %d 天", t.digest, days, w.window))
	}
	if t.maxSchema < w.schema {
		add("schema", "FAIL", fmt.Sprintf("%s 最高支持 %d，当前 %d（contract 已删旧列）", t.version, t.maxSchema, w.schema))
	} else {
		add("schema", "PASS", fmt.Sprintf("%s 支持 schema %d，当前 %d", t.version, t.maxSchema, w.schema))
	}
	if w.configs[t.config] {
		add("配置", "PASS", t.config+" 存在")
	} else {
		add("配置", "FAIL", t.config+" 已被清理")
	}

	var unknown []string
	for _, f := range t.flags {
		if !w.flags[f] {
			unknown = append(unknown, f)
		}
	}
	if len(unknown) > 0 {
		add("开关", "WARN", "目标版本不认识："+strings.Join(unknown, ","))
	} else {
		add("开关", "PASS", "目标版本认识当前开关")
	}

	goOn := true
	for _, r := range rs {
		if r.verdict == "FAIL" {
			goOn = false
		}
	}
	return rs, goOn
}

func run(name string, w world, t target) bool {
	fmt.Println("== " + name + " ==")
	fmt.Printf("%-8s %-6s %s\n", "LAYER", "RESULT", "DETAIL")
	rs, ok := check(w, t)
	for _, r := range rs {
		fmt.Printf("%-8s %-6s %s\n", r.layer, r.verdict, r.detail)
	}
	if ok {
		fmt.Println("verdict  GO     没有 FAIL；可回滚，回滚后 10 分钟内验证核心指标")
	} else {
		fmt.Println("verdict  NO-GO  有 FAIL；先停写 / forward-fix / 恢复被删结构，别盲退")
	}
	fmt.Println()
	return ok
}

func main() {
	w := world{
		oldReady:   true,
		killSwitch: "checkout.v2",
		retention:  map[string]int{"sha256:bbb": 45, "sha256:ddd": 45, "sha256:eee": 5},
		schema:     42,
		configs:    map[string]bool{"cfg-41": true, "cfg-42": true},
		flags:      map[string]bool{"checkout.v2": true},
		window:     30,
	}
	a := target{version: "v1.2.0", digest: "sha256:bbb", maxSchema: 41, config: "cfg-41"}
	b := target{version: "v1.3.1", digest: "sha256:ddd", maxSchema: 42, config: "cfg-42", flags: []string{"checkout.v2", "dark-mode"}}
	c := target{version: "v1.2.9", digest: "sha256:eee", maxSchema: 42, config: "cfg-41"}

	aOK := run("A 跨 contract：旧列已删，目标只支持 schema 41", w, a)
	bOK := run("B 同 schema hotfix：目标认识 schema 42，但多一个未知开关", w, b)
	cOK := run("C 同 schema 但制品快过期：只保留 5 天", w, c)

	state := func(ok bool) string {
		if ok {
			return "GO"
		}
		return "NO-GO"
	}
	fmt.Printf("汇总：A=%s B=%s C=%s\n", state(aOK), state(bOK), state(cOK))
	if !aOK || !bOK || cOK {
		os.Exit(1)
	}
}
