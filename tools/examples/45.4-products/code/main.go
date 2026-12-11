// 45.4 原理层：把「这条查询该得几分」先手算出来，当作三款产品的对账指纹。
//
// 为什么需要这个指纹：Elasticsearch / OpenSearch / Solr 都说自己底层是 Lucene，
// 但「同一批文档、同一段查询、同一个打分公式」到底会给出同一个数字吗？
// 如果没有一个脱离产品的基准，读者只能相信厂商的话。
// 这个程序不连任何服务，只用 Go 标准库把 BM25 的算术走一遍，
// 输出一串分数；生产层再把三款产品返回的 _score 拿来逐位对齐。
//
// BM25 的公式本身（k1、b、idf 该怎么理解）在 45.2 讲透，这里只把它当「身份证」用：
// 同一个输入必须算出同一个数，才谈得上「同一个内核」。
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"unicode"
)

type doc struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

// 与 Lucene 的 standard analyzer 在纯英文语料上等价的最小分词：
// 按「非字母非数字」切，转小写。中文语料要另配词典分词，那部分见 45.1。
func analyze(s string) []string {
	var out []string
	var cur []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, unicode.ToLower(r))
			continue
		}
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

func load(path string) ([]doc, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var docs []doc
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var d doc
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, sc.Err()
}

func main() {
	const (
		term = "phone" // 查询词：只查一个词，免得把多个词的分值合成也算进来
		k1   = 1.2     // 词频饱和参数：出现几次之后就不再加分（45.2 有推导）
		b    = 0.75    // 长度归一参数：长文档打折的力度
	)

	docs, err := load("../corpus.ndjson")
	if err != nil {
		fmt.Println("读语料失败：", err)
		os.Exit(1)
	}

	// 第一步：每篇文档切出几个词（dl = document length，字段长度）
	type stat struct {
		d  doc
		dl int
		tf int
	}
	stats := make([]stat, 0, len(docs))
	sumDL, docFreq := 0, 0
	for _, d := range docs {
		toks := analyze(d.Title)
		tf := 0
		for _, t := range toks {
			if t == term {
				tf++
			}
		}
		if tf > 0 {
			docFreq++
		}
		sumDL += len(toks)
		stats = append(stats, stat{d: d, dl: len(toks), tf: tf})
	}

	// 第二步：N（有该字段的文档数）、n（含该词的文档数）、avgdl（平均长度）
	N, n := len(docs), docFreq
	avgdl := float64(sumDL) / float64(N)

	// 第三步：idf = ln(1 + (N-n+0.5)/(n+0.5))；到处都有的词，这个数接近 0
	idf := math.Log(1 + (float64(N-n)+0.5)/(float64(n)+0.5))

	fmt.Printf("语料：%d 篇（../corpus.ndjson），查询词 %q\n", N, term)
	fmt.Printf("N=%d（有该字段的文档数） n=%d（含该词的文档数） avgdl=%.4f（平均字段长度）\n", N, n, avgdl)
	fmt.Printf("idf = ln(1 + (%d-%d+0.5)/(%d+0.5)) = %.7f\n\n", N, n, n, idf)

	// 第四步：逐篇算分。tf 归一化 + 长度归一化，再乘 idf 和 (k1+1)
	type row struct {
		id    int
		dl    int
		tf    int
		score float64
	}
	var rows []row
	for _, s := range stats {
		if s.tf == 0 {
			continue
		}
		norm := float64(s.tf) / (float64(s.tf) + k1*(1-b+b*float64(s.dl)/avgdl))
		rows = append(rows, row{id: s.d.ID, dl: s.dl, tf: s.tf, score: idf * norm * (k1 + 1)})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		return rows[i].id < rows[j].id
	})

	fmt.Printf("%-4s %-6s %-4s %-12s %s\n", "文档", "长度", "词频", "BM25 分数", "标题")
	for _, r := range rows {
		var title string
		for _, s := range stats {
			if s.d.ID == r.id {
				title = s.d.Title
			}
		}
		fmt.Printf("%-6d %-8d %-6d %-14.7f %s\n", r.id, r.dl, r.tf, r.score, title)
	}

	// 第五步：把这一串分数压成一个短指纹，生产层拿它对齐
	var sb strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&sb, "%d:%.7f|", r.id, r.score)
	}
	sum := sha256.Sum256([]byte(sb.String()))
	fmt.Printf("\n指纹（前 12 位十六进制）= %x\n", sum[:6])
	fmt.Println("生产层要验的只有一件事：三款产品算出同一串分数，就是同一套打分内核。")
}
