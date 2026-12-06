package main

import (
	"fmt"
	"sort"
	"strings"
)

// 一个最小倒排索引：term → 有序的 docID 列表（posting list）。
// 真实系统要分词、归一化、停用词、位置信息（短语查询）和压缩编码；
// 这里只演示「建表、求交、前缀」三件事。
type invIndex struct {
	terms map[string][]int
	docs  []string
}

func buildInverted(docs []string) *invIndex {
	ix := &invIndex{terms: map[string][]int{}, docs: docs}
	for id, doc := range docs {
		for _, w := range strings.Fields(strings.ToLower(doc)) {
			ps := ix.terms[w]
			// 同一个词在同一篇文档里可能出现多次；posting list 只留一个 docID。
			if len(ps) == 0 || ps[len(ps)-1] != id {
				ix.terms[w] = append(ps, id)
			}
		}
	}
	return ix
}

// intersect 对两个有序列表求交，复杂度 O(m+n)。
func intersect(a, b []int) []int {
	var out []int
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

// query 把多个词的 posting list 依次求交；没有词时返回空。
func (ix *invIndex) query(words ...string) []int {
	if len(words) == 0 {
		return nil
	}
	out := append([]int(nil), ix.terms[words[0]]...)
	for _, w := range words[1:] {
		out = intersect(out, ix.terms[w])
	}
	return out
}

// prefix 返回所有以 p 开头的 term；term dictionary 有序，所以是一次连续扫描。
func (ix *invIndex) prefix(p string) []string {
	var keys []string
	for k := range ix.terms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	i := sort.SearchStrings(keys, p)
	var out []string
	for ; i < len(keys) && strings.HasPrefix(keys[i], p); i++ {
		out = append(out, keys[i])
	}
	return out
}

func (ix *invIndex) dump() {
	var keys []string
	for k := range ix.terms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-8s → %v\n", k, ix.terms[k])
	}
}

func invertedDemo() {
	docs := []string{
		"go map hash table",
		"go slice array",
		"b+ tree index",
		"inverted index search",
		"go index range scan",
		"sql b+ tree range",
	}
	fmt.Println()
	fmt.Println("== ⑥ 倒排：term dictionary + posting list ==")
	ix := buildInverted(docs)
	fmt.Println("文档：")
	for i, d := range docs {
		fmt.Printf("  doc%d: %s\n", i, d)
	}
	fmt.Println("词表（term → docID 列表）：")
	ix.dump()
	fmt.Printf("查 go AND index → %v\n", ix.query("go", "index"))
	fmt.Printf("查 b+ AND tree → %v\n", ix.query("b+", "tree"))
	fmt.Printf("前缀 in* → %v\n", ix.prefix("in"))
	fmt.Printf("前缀 ra* → %v\n", ix.prefix("ra"))
}
