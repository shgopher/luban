// 原理版：中文 bigram 倒排索引 + 标签别名归一 + 审核态过滤 + 打分。
// 不依赖任何中间件，go run ./cmd/principle 直接跑。
package main

import (
	"fmt"
	"sort"
	"strings"
)

type doc struct {
	id    int
	title string
	body  string
	state int // 1 已通过 2 待审 3 下架
	tags  []string
}

// 别名表：不同写法指向同一个规范话题名。
var alias = map[string]string{
	"双十一避坑": "双11避坑",
	"双11避坑":  "双11避坑",
	"购物":    "购物",
	"定金":    "定金",
}

func normTag(raw string) string {
	t := strings.TrimSpace(strings.Trim(raw, "#＃ "))
	if c, ok := alias[t]; ok {
		return c
	}
	return t
}

// bigrams 把一串字切成相邻两字。中文没有空格，两字窗口是最朴素、却能直接用的切词。
func bigrams(s string) []string {
	r := []rune(strings.ToLower(s))
	var out []string
	for i := 0; i+1 < len(r); i++ {
		if r[i] == ' ' || r[i+1] == ' ' || r[i] == '，' || r[i+1] == '，' || r[i] == '：' || r[i+1] == '：' {
			continue
		}
		out = append(out, string(r[i:i+2]))
	}
	return out
}

func count(tokens []string, term string) int {
	n := 0
	for _, t := range tokens {
		if t == term {
			n++
		}
	}
	return n
}

func main() {
	docs := []doc{
		{1, "双11避坑指南：先看这三条", "先查历史价格，再看定金规则，最后看运费险", 1, []string{"双十一避坑", "购物"}},
		{2, "双11避坑：定金和订金的区别", "定金不退，订金可退，付款前看清", 1, []string{"#双11避坑#", "定金"}},
		{3, "双11避坑黑名单", "这份名单里都是刷单店铺", 2, []string{"双十一避坑"}},
		{4, "双11避坑旧帖", "去年的避坑经验，已经部分失效", 3, []string{"双11避坑"}},
		{5, "双11购物车清单", "洗衣液、纸巾和猫粮", 1, []string{"购物"}},
	}

	// 1. 标签归一：只统计 state=1 的内容进话题页。
	raw, canon := map[string]int{}, map[string]int{}
	for _, d := range docs {
		if d.state != 1 {
			continue
		}
		for _, t := range d.tags {
			raw[t]++
			canon[normTag(t)]++
		}
	}
	fmt.Println("== 1. 话题标签归一（只算 state=1 已通过）==")
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  归一前 %-14s %d\n", k, raw[k])
	}
	keys = keys[:0]
	for k := range canon {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  归一后 %-14s %d\n", k, canon[k])
	}

	// 2. 倒排索引：只给 state=1 的内容建索引。
	posting := map[string][]int{}
	for _, d := range docs {
		if d.state != 1 {
			continue
		}
		seen := map[string]bool{}
		for _, tok := range append(bigrams(d.title), bigrams(d.body)...) {
			if !seen[tok] {
				posting[tok] = append(posting[tok], d.id)
				seen[tok] = true
			}
		}
	}

	// 3. 搜索与打分：标题命中权重 2、正文命中权重 1；同分 id 大的在前。
	fmt.Println("\n== 2. 搜索「避坑 定金」（只含 state=1）==")
	terms := strings.Fields("避坑 定金")
	type hit struct {
		id    int
		title string
		score int
	}
	var hits []hit
	for _, d := range docs {
		if d.state != 1 {
			continue
		}
		titleToks, bodyToks := bigrams(d.title), bigrams(d.body)
		score := 0
		for _, term := range terms {
			for _, q := range bigrams(term) {
				score += 2*count(titleToks, q) + count(bodyToks, q)
			}
		}
		if score > 0 {
			hits = append(hits, hit{d.id, d.title, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].id > hits[j].id
	})
	for i, h := range hits {
		fmt.Printf("  #%d doc=%d score=%d %s\n", i+1, h.id, h.score, h.title)
	}
	fmt.Printf("倒排表「避坑」命中的 doc: %v\n", posting["避坑"])
}