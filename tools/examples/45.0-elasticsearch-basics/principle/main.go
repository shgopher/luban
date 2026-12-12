package main

// 原理版：查询 DSL 在 ES 内部被翻译成什么。
// 不启动 Elasticsearch：同一个 6 条文档的小语料，手工实现
// match（分词 → 查倒排 → 取并集）、term（原样查词典）、
// range（按值扫）、bool（must 与 filter 求交集），
// 让"一条 JSON 查询 → 一串集合运算"看得见。

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// 语料与生产版 _bulk 灌进 ES 的 6 条完全一致；
// terms 是 smartcn 切出来的词（见正文 _analyze 对账）。
var docs = []struct {
	id       string
	terms    []string
	category string
	price    float64
}{
	{"doc0", []string{"手机", "维修", "换", "屏幕"}, "维修服务", 80.00},
	{"doc1", []string{"手机", "屏幕", "保护膜"}, "配件", 19.90},
	{"doc2", []string{"笔记本", "电脑", "维修"}, "维修服务", 150.00},
	{"doc3", []string{"屏幕", "清洁剂", "手机", "适用"}, "配件", 12.50},
	{"doc4", []string{"手机", "电池", "更换"}, "配件", 99.00},
	{"doc5", []string{"手机", "维修", "屏幕", "维修", "电池", "维修", "主", "板", "维修", "摄像头", "维修", "手机", "屏幕", "维修", "教程"}, "维修服务", 200.00},
}

// 词典：查询侧分词用（写入侧的 terms 已经是切好的）
var dict = []string{"手机", "维修", "屏幕", "电池", "笔记本", "电脑",
	"摄像头", "保护膜", "清洁剂", "更换", "适用", "教程", "换", "总成"}

func tokenize(s string) []string {
	var out []string
	for _, r := range s {
		out = append(out, string(r)) // 先全部按字切，再从左到右贪心拼最长词
	}
	var words []string
	for i := 0; i < len(out); {
		best := out[i]
		for _, w := range dict {
			end := i + len([]rune(w))
			if end <= len(out) && strings.Join(out[i:end], "") == w && len([]rune(w)) > len([]rune(best)) {
				best = w
			}
		}
		words = append(words, best)
		i += len([]rune(best))
	}
	return words
}

var postings = map[string]map[string]bool{} // term -> 含这个词的文档集合
var byCat = map[string]map[string]bool{}

func build() {
	for _, d := range docs {
		for _, t := range d.terms {
			if postings[t] == nil {
				postings[t] = map[string]bool{}
			}
			postings[t][d.id] = true
		}
		if byCat[d.category] == nil {
			byCat[d.category] = map[string]bool{}
		}
		byCat[d.category][d.id] = true
	}
}

func ids(set map[string]bool) string {
	var l []string
	for id := range set {
		l = append(l, id)
	}
	sort.Strings(l)
	if len(l) == 0 {
		return "∅"
	}
	return strings.Join(l, " ")
}

// eval 递归地把一层 DSL 翻译成一次集合运算，边算边打印怎么算的
func eval(label string, node map[string]any) map[string]bool {
	for kind, v := range node {
		body := v.(map[string]any)
		switch kind {
		case "match":
			for field, arg := range body {
				text, op := "", "or"
				switch a := arg.(type) {
				case string:
					text = a
				case map[string]any:
					text = a["query"].(string)
					if a["operator"] == "and" {
						op = "and"
					}
				}
				terms := tokenize(text)
				fmt.Printf("  %s: match %s=%q → 分词 %v → 逐词查倒排\n", label, field, text, terms)
				var res map[string]bool
				for _, t := range terms {
					hit := postings[t]
					if hit == nil {
						hit = map[string]bool{}
					}
					fmt.Printf("    「%s」→ {%s}\n", t, ids(hit))
					if res == nil {
						res = map[string]bool{}
						for id := range hit {
							res[id] = true
						}
					} else if op == "or" {
						for id := range hit {
							res[id] = true
						}
					} else { // and：留在结果里的必须是每个词都命中的
						for id := range res {
							if !hit[id] {
								delete(res, id)
							}
						}
					}
				}
				if res == nil {
					res = map[string]bool{}
				}
				fmt.Printf("    %s 合并 → {%s}\n", op, ids(res))
				return res
			}
		case "term":
			for field, val := range body {
				key := fmt.Sprintf("%v", val)
				if field == "title" { // text 字段：拿原串查词典
					fmt.Printf("  %s: term %s=%q → 不分词，拿原串查词典 → ", label, field, key)
					if postings[key] == nil {
						fmt.Printf("词典里没有这个词 → ∅\n")
						return map[string]bool{}
					}
					fmt.Printf("{%s}\n", ids(postings[key]))
					return postings[key]
				}
				// keyword 字段：值没有分词这回事，直接按整值匹配
				fmt.Printf("  %s: term %s=%q → keyword 整值匹配 → {%s}\n", label, field, key, ids(byCat[key]))
				if byCat[key] == nil {
					return map[string]bool{}
				}
				return byCat[key]
			}
		case "range":
			for field, cond := range body {
				m := cond.(map[string]any)
				gte, hasGte := m["gte"].(float64)
				lt, hasLt := m["lt"].(float64)
				res := map[string]bool{}
				condStr := ""
				if hasGte {
					condStr += fmt.Sprintf(">=%.0f ", gte)
				}
				if hasLt {
					condStr += fmt.Sprintf("<%.0f", lt)
				}
				fmt.Printf("  %s: range %s %s→ 逐篇比较价格\n", label, field, condStr)
				for _, d := range docs {
					mark := "✗"
					ok := true
					if hasGte {
						ok = ok && d.price >= gte
					}
					if hasLt {
						ok = ok && d.price < lt
					}
					if ok {
						res[d.id] = true
						mark = "✓"
					}
					fmt.Printf("    %s price=%.2f %s\n", d.id, d.price, mark)
				}
				fmt.Printf("    命中 {%s}\n", ids(res))
				return res
			}
		case "bool":
			res := map[string]bool{}
			first := true
			for _, clause := range []string{"must", "filter"} {
				arr := body[clause].([]any)
				for _, c := range arr {
					sub := eval(label+"/"+clause, c.(map[string]any))
					if first {
						for id := range sub {
							res[id] = true
						}
						first = false
					} else {
						for id := range res {
							if !sub[id] {
								delete(res, id)
							}
						}
					}
				}
			}
			fmt.Printf("  %s: must ∩ filter → {%s}\n", label, ids(res))
			return res
		}
	}
	return map[string]bool{}
}

func run(label, q string) {
	fmt.Printf("\n%s\n", label)
	var node map[string]any
	if err := json.Unmarshal([]byte(q), &node); err != nil {
		panic(err)
	}
	res := eval("q", node)
	fmt.Printf("  命中 %d 篇: {%s}\n", len(res), ids(res))
}

func main() {
	build()
	run("① match「手机屏幕」（默认 or）", `{"match": {"title": "手机屏幕"}}`)
	run("② match + operator and", `{"match": {"title": {"query": "手机屏幕", "operator": "and"}}}`)
	run("③ term「手机屏幕」", `{"term": {"title": "手机屏幕"}}`)
	run("④ term「屏幕」", `{"term": {"title": "屏幕"}}`)
	run("⑤ term category=维修服务", `{"term": {"category": "维修服务"}}`)
	run("⑥ range price >= 100", `{"range": {"price": {"gte": 100}}}`)
	run("⑦ bool: must(match) + filter(range)", `{"bool": {"must": [{"match": {"title": "手机屏幕"}}], "filter": [{"range": {"price": {"lt": 100}}}]}}`)
}
