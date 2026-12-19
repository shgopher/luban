// detector 对比两份 OpenAPI 3.0 JSON，按「谁依赖它」判断变更会不会让前端炸。
// 用法：go run . v1.json v2-breaking.json
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type Spec struct {
	Paths      map[string]map[string]any `json:"paths"`
	Components struct {
		Schemas map[string]map[string]any `json:"schemas"`
	} `json:"components"`
}

type Hit struct {
	level  string // 破坏级 / 警告 / 提示
	loc    string
	change string
	who    string
}

var order = map[string]int{"破坏级": 0, "警告": 0, "提示": 0}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "用法: detector <old.json> <new.json>")
		os.Exit(2)
	}
	old, err := load(os.Args[1])
	if err != nil {
		panic(err)
	}
	nw, err := load(os.Args[2])
	if err != nil {
		panic(err)
	}
	var hits []Hit
	hits = append(hits, comparePaths(old, nw)...)
	for _, h := range hits {
		order[h.level]++
		fmt.Printf("[%s] %s | %s | %s\n", h.level, h.loc, h.change, h.who)
	}
	fmt.Printf("汇总: 破坏级=%d 警告=%d 提示=%d\n", order["破坏级"], order["警告"], order["提示"])
	if order["破坏级"] > 0 {
		os.Exit(1)
	}
}

func load(path string) (*Spec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Spec
	return &s, json.Unmarshal(b, &s)
}

func comparePaths(old, nw *Spec) []Hit {
	dedup := map[string][]string{} // key => locations
	changeOf := map[string]Hit{}
	add := func(h Hit) {
		key := h.level + "|" + h.change
		dedup[key] = append(dedup[key], h.loc)
		if _, ok := changeOf[key]; !ok {
			changeOf[key] = h
		}
	}

	// sorted paths for deterministic output
	paths := make([]string, 0, len(old.Paths))
	for p := range old.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, p := range paths {
		oldItem := old.Paths[p]
		newItem, ok := nw.Paths[p]
		if !ok {
			add(Hit{"破坏级", "paths " + p, "删除路径 " + p, "前端（调用方）"})
			continue
		}
		methods := make([]string, 0, len(oldItem))
		for m := range oldItem {
			methods = append(methods, m)
		}
		sort.Strings(methods)
		for _, m := range methods {
			opOld, ok := asMap(oldItem[m])
			if !ok {
				continue
			}
			opNew, ok := asMap(newItem[m])
			if !ok {
				add(Hit{"破坏级", strings.ToUpper(m) + " " + p, "删除操作 " + strings.ToUpper(m) + " " + p, "前端（调用方）"})
				continue
			}
			loc := strings.ToUpper(m) + " " + p
			compareParams(old, nw, loc, opOld, opNew, add)
			compareRequestBody(old, nw, loc, opOld, opNew, add)
			compareResponses(old, nw, loc, opOld, opNew, add)
		}
	}

	keys := make([]string, 0, len(dedup))
	for k := range dedup {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := changeOf[keys[i]], changeOf[keys[j]]
		if a.level != b.level {
			return levelRank(a.level) < levelRank(b.level)
		}
		return dedup[keys[i]][0] < dedup[keys[j]][0]
	})
	out := []Hit{}
	for _, k := range keys {
		h := changeOf[k]
		locs := dedup[k]
		h.loc = locs[0]
		if len(locs) > 1 {
			h.loc += fmt.Sprintf("（另 %d 处同源）", len(locs)-1)
		}
		out = append(out, h)
	}
	return out
}

func levelRank(l string) int {
	switch l {
	case "破坏级":
		return 0
	case "警告":
		return 1
	}
	return 2
}

func compareParams(old, nw *Spec, loc string, opOld, opNew map[string]any, add func(Hit)) {
	oldParams := paramsMap(opOld)
	newParams := paramsMap(opNew)
	for k, p := range oldParams {
		np, ok := newParams[k]
		if !ok {
			add(Hit{"破坏级", loc + " param:" + paramLabel(k), "删除参数 " + paramLabel(k), "前端（调用方）"})
			continue
		}
		if !boolField(p, "required") && boolField(np, "required") {
			add(Hit{"破坏级", loc + " param:" + paramLabel(k), "参数从可选变必填 " + paramLabel(k), "前端（调用方）"})
		}
	}
	for k, np := range newParams {
		if _, ok := oldParams[k]; !ok && boolField(np, "required") {
			add(Hit{"破坏级", loc + " param:" + paramLabel(k), "新增必填参数 " + paramLabel(k), "前端（调用方）"})
		}
	}
}

func paramLabel(k string) string {
	// k 是 "in:name"（如 query:limit），输出只留参数名
	if i := strings.Index(k, ":"); i >= 0 {
		return k[i+1:]
	}
	return k
}

func paramsMap(op map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	arr, _ := op["parameters"].([]any)
	for _, raw := range arr {
		p, ok := asMap(raw)
		if !ok {
			continue
		}
		name, _ := p["name"].(string)
		in, _ := p["in"].(string)
		out[in+":"+name] = p
	}
	return out
}

func compareRequestBody(old, nw *Spec, loc string, opOld, opNew map[string]any, add func(Hit)) {
	bodyOld, ok1 := requestSchema(opOld)
	bodyNew, ok2 := requestSchema(opNew)
	if !ok1 && !ok2 {
		return
	}
	if ok1 && !ok2 {
		add(Hit{"破坏级", loc + " body", "删除请求体", "前端（提交方）"})
		return
	}
	if !ok1 && ok2 {
		// 新版本新增请求体；如果必填则老客户端会失败
		if boolField(asMapOrEmpty(opNew["requestBody"]), "required") {
			add(Hit{"破坏级", loc + " body", "新增必填请求体", "前端（提交方）"})
		}
		return
	}
	compareSchema(old, nw, bodyOld, bodyNew, loc+" body", "前端（提交方）", add)
}

func compareResponses(old, nw *Spec, loc string, opOld, opNew map[string]any, add func(Hit)) {
	oldResp, _ := asMap(opOld["responses"])
	newResp, _ := asMap(opNew["responses"])
	keys := make([]string, 0, len(oldResp))
	for code := range oldResp {
		keys = append(keys, code)
	}
	sort.Strings(keys)
	for _, code := range keys {
		rOld, _ := asMap(oldResp[code])
		rNew, ok := asMap(newResp[code])
		if !ok {
			add(Hit{"破坏级", loc + " -> " + code, "删除响应码 " + code, "前端（分支逻辑）"})
			continue
		}
		sOld, ok1 := responseSchema(rOld)
		sNew, ok2 := responseSchema(rNew)
		if !ok1 || !ok2 {
			continue
		}
		compareSchema(old, nw, sOld, sNew, loc+" -> "+code, "前端（读取方）", add)
	}
}

func requestSchema(op map[string]any) (map[string]any, bool) {
	rb, ok := asMap(op["requestBody"])
	if !ok {
		return nil, false
	}
	return contentSchema(rb)
}

func responseSchema(resp map[string]any) (map[string]any, bool) {
	return contentSchema(resp)
}

func contentSchema(node map[string]any) (map[string]any, bool) {
	content, ok := asMap(node["content"])
	if !ok {
		return nil, false
	}
	mt, ok := asMap(content["application/json"])
	if !ok {
		return nil, false
	}
	return asMap(mt["schema"])
}

// compareSchema 递归比较一个 schema（处理 $ref / array / object）。
func compareSchema(old, nw *Spec, sOld, sNew map[string]any, loc, who string, add func(Hit)) {
	sOld = resolve(old, sOld)
	sNew = resolve(nw, sNew)
	if sOld == nil || sNew == nil {
		return
	}
	if tOld, _ := sOld["type"].(string); tOld == "array" {
		itemOld, _ := asMap(sOld["items"])
		itemNew, _ := asMap(sNew["items"])
		compareSchema(old, nw, itemOld, itemNew, loc+"[]", who, add)
		return
	}
	propsOld, ok1 := asMap(sOld["properties"])
	propsNew, ok2 := asMap(sNew["properties"])
	if !ok1 {
		return
	}
	if !ok2 {
		propsNew = map[string]any{}
	}
	reqOld := stringSet(sOld["required"])
	reqNew := stringSet(sNew["required"])
	names := make([]string, 0, len(propsOld))
	for name := range propsOld {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		pOld, _ := asMap(propsOld[name])
		pNewRaw, exists := propsNew[name]
		if !exists {
			add(Hit{"破坏级", loc + "." + name, "删除字段 " + name, who})
			continue
		}
		pNew, _ := asMap(pNewRaw)
		compareProperty(old, nw, name, pOld, pNew, loc+"."+name, who, add)
	}
	// 新增字段：必填是破坏级，可选是提示
	newNames := make([]string, 0, len(propsNew))
	for name := range propsNew {
		newNames = append(newNames, name)
	}
	sort.Strings(newNames)
	for _, name := range newNames {
		if _, existed := propsOld[name]; existed {
			continue
		}
		pNew, _ := asMap(propsNew[name])
		if reqNew[name] && !reqOld[name] {
			add(Hit{"破坏级", loc + "." + name, "新增必填字段 " + name, who})
		} else if reqNew[name] {
			add(Hit{"破坏级", loc + "." + name, "新增必填字段 " + name, who})
		} else {
			add(Hit{"提示", loc + "." + name, "新增可选字段 " + name, who})
		}
		_ = pNew
	}
}

func compareProperty(old, nw *Spec, name string, pOld, pNew map[string]any, loc, who string, add func(Hit)) {
	tOld, _ := pOld["type"].(string)
	tNew, _ := pNew["type"].(string)
	if tOld != "" && tNew != "" && tOld != tNew {
		add(Hit{"破坏级", loc, fmt.Sprintf("字段类型变更 %s -> %s", tOld, tNew), who})
	}
	fOld, _ := pOld["format"].(string)
	fNew, _ := pNew["format"].(string)
	if tOld == tNew && fOld != "" && fNew != "" && fOld != fNew {
		if fOld == "int32" && fNew == "int64" {
			add(Hit{"提示", loc, "类型放宽 int32 -> int64", who})
		} else {
			add(Hit{"破坏级", loc, fmt.Sprintf("字段格式变更 %s -> %s", fOld, fNew), who})
		}
	}
	if tOld == "array" {
		itemOld, _ := asMap(pOld["items"])
		itemNew, _ := asMap(pNew["items"])
		compareSchema(old, nw, itemOld, itemNew, loc+"[]", who, add)
	}
	eOld, _ := pOld["enum"].([]any)
	eNew, _ := pNew["enum"].([]any)
	if len(eOld) > 0 || len(eNew) > 0 {
		setOld := stringSet(eOld)
		setNew := stringSet(eNew)
		removed, added := []string{}, []string{}
		for v := range setOld {
			if !setNew[v] {
				removed = append(removed, v)
			}
		}
		for v := range setNew {
			if !setOld[v] {
				added = append(added, v)
			}
		}
		sort.Strings(removed)
		sort.Strings(added)
		if len(removed) > 0 {
			add(Hit{"破坏级", loc + ".enum", "枚举收窄：删除 " + strings.Join(quoteAll(removed), ", "), who})
		}
		if len(added) > 0 {
			add(Hit{"警告", loc + ".enum", "枚举新增：" + strings.Join(quoteAll(added), ", "), "前端（穷举 switch 需有 default）"})
		}
	}
}

func resolve(s *Spec, node map[string]any) map[string]any {
	for i := 0; i < 5 && node != nil; i++ {
		ref, ok := node["$ref"].(string)
		if !ok {
			return node
		}
		name := ref[strings.LastIndex(ref, "/")+1:]
		node = s.Components.Schemas[name]
	}
	return node
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asMapOrEmpty(v any) map[string]any {
	m, _ := asMap(v)
	if m == nil {
		return map[string]any{}
	}
	return m
}

func boolField(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func stringSet(v any) map[string]bool {
	out := map[string]bool{}
	arr, _ := v.([]any)
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out[s] = true
		}
	}
	return out
}

func quoteAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = `"` + x + `"`
	}
	return out
}