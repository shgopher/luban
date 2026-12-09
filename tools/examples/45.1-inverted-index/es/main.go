// 45.1 倒排索引与分词：生产层演示（真实 Elasticsearch 8.15.3）
//
// 跑法：../code 里是原理层；这里连真实 ES：
//
//	ES_URL=http://127.0.0.1:9220 go run .
//
// 它按正文顺序做八件事：
//  1. 打印环境（版本 / 健康 / 已装插件）；
//  2. 同一句话在 standard、smartcn、whitespace 三种分析器下的切分；
//  3. 建一个“索引侧 standard、查询侧 whitespace”的坏索引 shop_v1，灌 5 条商品；
//  4. 查“手机屏幕”得到 0 条，再用 _analyze 把两侧的切分摆出来；
//  5. 建 smartcn 索引 shop_v2，_reindex 迁移，用别名原子切换，再查同一个词；
//  6. 用 _termvectors 看一条倒排列表里到底存了什么；
//  7. 同一批文档上 match 与 match_phrase 的差别；
//  8. 字段关掉 positions 后，短语查询返回的真实报错。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"time"
)

var base = func() string {
	if v := os.Getenv("ES_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:9220"
}()

var client = &http.Client{Timeout: 30 * time.Second}

var docs = []struct {
	id, title string
	price     int
}{
	{"1", "手机维修换屏幕", 199},
	{"2", "手机屏幕保护膜", 29},
	{"3", "笔记本电脑维修", 399},
	{"4", "屏幕清洁剂手机适用", 19},
	{"5", "手机电池更换", 99},
}

// do 发一个请求，返回状态码和原始响应体；ES 的报错信息本身就是要展示的证据。
func do(method, path string, body any) (int, []byte) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, r)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "连不上 %s：%v\n先按 README 起一个 ES。\n", base, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// mustDo 用于“失败就该停”的步骤。
func mustDo(method, path string, body any) []byte {
	code, out := do(method, path, body)
	if code >= 300 {
		panic(fmt.Sprintf("%s %s -> %d %s", method, path, code, out))
	}
	return out
}

type analyzeResp struct {
	Tokens []struct {
		Token    string `json:"token"`
		Position int    `json:"position"`
	} `json:"tokens"`
}

func analyze(analyzer, text string) []string {
	var r analyzeResp
	json.Unmarshal(mustDo("POST", "/_analyze", map[string]any{
		"analyzer": analyzer, "text": text,
	}), &r)
	out := make([]string, len(r.Tokens))
	for i, t := range r.Tokens {
		out[i] = t.Token
	}
	return out
}

// analyzeField 用字段自己的“索引期分析器”切分：field 参数一给，ES 就按 mapping 来。
func analyzeField(index, field, text string) []string {
	var r analyzeResp
	json.Unmarshal(mustDo("POST", "/"+index+"/_analyze", map[string]any{
		"field": field, "text": text,
	}), &r)
	out := make([]string, len(r.Tokens))
	for i, t := range r.Tokens {
		out[i] = t.Token
	}
	return out
}

type searchResp struct {
	Hits struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		Hits []struct {
			Source struct {
				Title string `json:"title"`
			} `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

func search(index string, query map[string]any) (int, []string) {
	var r searchResp
	json.Unmarshal(mustDo("POST", "/"+index+"/_search", map[string]any{
		"query": query, "_source": []string{"title"}, "size": 10,
	}), &r)
	titles := make([]string, len(r.Hits.Hits))
	for i, h := range r.Hits.Hits {
		titles[i] = h.Source.Title
	}
	sort.Strings(titles)
	return r.Hits.Total.Value, titles
}

const v1Mapping = `{
 "settings":{"number_of_shards":1,"number_of_replicas":0},
 "mappings":{"properties":{
   "title":{"type":"text","analyzer":"standard","search_analyzer":"whitespace"},
   "price":{"type":"integer"}
 }}}`

const v2Mapping = `{
 "settings":{"number_of_shards":1,"number_of_replicas":0},
 "mappings":{"properties":{
   "title":{"type":"text","analyzer":"smartcn","search_analyzer":"smartcn"},
   "price":{"type":"integer"}
 }}}`

func createIndex(index string, mapping string) {
	do("DELETE", "/"+index, nil) // 允许重跑
	code, out := do("PUT", "/"+index, json.RawMessage(mapping))
	if code >= 300 {
		panic(string(out))
	}
}

func bulk(index string) {
	var buf bytes.Buffer
	for _, d := range docs {
		fmt.Fprintf(&buf, "{\"index\":{\"_id\":%q}}\n", d.id)
		line, _ := json.Marshal(map[string]any{"title": d.title, "price": d.price})
		buf.Write(line)
		buf.WriteByte('\n')
	}
	req, _ := http.NewRequest("POST", base+"/"+index+"/_bulk?refresh=true", &buf)
	req.Header.Set("Content-Type", "application/x-ndjson")
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 || bytes.Contains(out, []byte(`"errors":true`)) {
		panic(string(out))
	}
}

func main() {
	fmt.Println("== 1. 环境 ==")
	code, root := do("GET", "/", nil)
	if code != 200 {
		fmt.Fprintf(os.Stderr, "ES 不可用：%d\n", code)
		os.Exit(1)
	}
	var info struct {
		Version struct {
			Number        string `json:"number"`
			LuceneVersion string `json:"lucene_version"`
			BuildFlavor   string `json:"build_flavor"`
			BuildType     string `json:"build_type"`
		} `json:"version"`
	}
	json.Unmarshal(root, &info)
	fmt.Printf("Elasticsearch %s（Lucene %s，%s/%s）\n",
		info.Version.Number, info.Version.LuceneVersion, info.Version.BuildFlavor, info.Version.BuildType)
	var health struct {
		Status string `json:"status"`
	}
	json.Unmarshal(mustDo("GET", "/_cluster/health", nil), &health)
	fmt.Printf("集群状态：%s\n", health.Status)
	_, plugins := do("GET", "/_cat/plugins?format=json", nil)
	var ps []struct {
		Component string `json:"component"`
		Version   string `json:"version"`
	}
	json.Unmarshal(plugins, &ps)
	for _, p := range ps {
		fmt.Printf("插件：%s %s\n", p.Component, p.Version)
	}

	fmt.Println("\n== 2. 同一句话，三种分析器 ==")
	const text = "手机维修换屏幕"
	for _, a := range []string{"standard", "smartcn", "whitespace"} {
		fmt.Printf("%-10s %v\n", a, analyze(a, text))
	}
	fmt.Println("（standard 按字切，smartcn 按词典切，whitespace 只按空白切——中文整句就是一个 term）")

	fmt.Println("\n== 3. 建坏索引 shop_v1：索引侧 standard、查询侧 whitespace ==")
	createIndex("shop_v1", v1Mapping)
	bulk("shop_v1")
	_, mp := do("GET", "/shop_v1/_mapping", nil)
	var mm struct {
		ShopV1 struct {
			Mappings struct {
				Properties map[string]struct {
					Analyzer       string `json:"analyzer"`
					SearchAnalyzer string `json:"search_analyzer"`
				} `json:"properties"`
			} `json:"mappings"`
		} `json:"shop_v1"`
	}
	json.Unmarshal(mp, &mm)
	fmt.Printf("title: analyzer=%s, search_analyzer=%s，文档数 %d\n",
		mm.ShopV1.Mappings.Properties["title"].Analyzer,
		mm.ShopV1.Mappings.Properties["title"].SearchAnalyzer, len(docs))

	fmt.Println("\n== 4. 数据在、词不在：查“手机屏幕” ==")
	for _, q := range []string{"手机屏幕", "手机", "手 机"} {
		n, titles := search("shop_v1", map[string]any{"match": map[string]any{"title": q}})
		fmt.Printf("查 %-6q → %d 条 %v\n", q, n, titles)
	}
	fmt.Printf("索引侧切分（field=title）     %v\n", analyzeField("shop_v1", "title", "手机屏幕"))
	fmt.Printf("查询侧切分（search_analyzer） %v\n", analyze("whitespace", "手机屏幕"))
	fmt.Println("（查询切出的是“手机屏幕”这一个 term，而词典里只有 手/机/屏/幕，所以 0 命中；索引本身是好的）")

	fmt.Println("\n== 5. 修：新索引 shop_v2 + _reindex + 别名原子切换 ==")
	createIndex("shop_v2", v2Mapping)
	var ri struct {
		Created int `json:"created"`
		Total   int `json:"total"`
	}
	json.Unmarshal(mustDo("POST", "/_reindex?wait_for_completion=true&refresh=true", map[string]any{
		"source": map[string]any{"index": "shop_v1"},
		"dest":   map[string]any{"index": "shop_v2"},
	}), &ri)
	fmt.Printf("_reindex：%d/%d 条\n", ri.Created, ri.Total)

	do("DELETE", "/shop", nil)
	mustDo("POST", "/_aliases", map[string]any{"actions": []any{
		map[string]any{"add": map[string]any{"index": "shop_v1", "alias": "shop"}},
	}})
	// 一次请求里“摘旧 + 挂新”，应用侧只看别名，不用改一行代码
	mustDo("POST", "/_aliases", map[string]any{"actions": []any{
		map[string]any{"remove": map[string]any{"index": "shop_v1", "alias": "shop"}},
		map[string]any{"add": map[string]any{"index": "shop_v2", "alias": "shop"}},
	}})
	_, aliases := do("GET", "/_cat/aliases/shop?format=json&h=alias,index", nil)
	var as []struct {
		Alias string `json:"alias"`
		Index string `json:"index"`
	}
	json.Unmarshal(aliases, &as)
	for _, a := range as {
		fmt.Printf("别名 %s → %s\n", a.Alias, a.Index)
	}
	n, titles := search("shop", map[string]any{"match": map[string]any{"title": "手机屏幕"}})
	fmt.Printf("通过别名再查“手机屏幕”→ %d 条 %v\n", n, titles)

	fmt.Println("\n== 6. 一条倒排列表里存了什么（doc2 的词条）==")
	_, tv := do("GET", "/shop_v2/_termvectors/2?fields=title&positions=true", nil)
	var tvr struct {
		TermVectors map[string]struct {
			Terms map[string]struct {
				TermFreq int `json:"term_freq"`
				Tokens   []struct {
					Position int `json:"position"`
				} `json:"tokens"`
			} `json:"terms"`
		} `json:"term_vectors"`
	}
	json.Unmarshal(tv, &tvr)
	terms := tvr.TermVectors["title"].Terms
	names := make([]string, 0, len(terms))
	for t := range terms {
		names = append(names, t)
	}
	sort.Strings(names)
	for _, t := range names {
		fmt.Printf("%-4s tf=%d positions=%v\n", t, terms[t].TermFreq, []int{terms[t].Tokens[0].Position})
	}

	fmt.Println("\n== 7. 词都出现 ≠ 相邻：match vs match_phrase ==")
	n1, t1 := search("shop_v2", map[string]any{"match": map[string]any{"title": "手机 屏幕"}})
	n2, t2 := search("shop_v2", map[string]any{"match_phrase": map[string]any{"title": "手机 屏幕"}})
	fmt.Printf("match        → %d 条 %v\n", n1, t1)
	fmt.Printf("match_phrase → %d 条 %v\n", n2, t2)

	fmt.Println("\n== 8. 关掉 positions 的字段做短语查询 ==")
	do("DELETE", "/shop_v3", nil)
	mustDo("PUT", "/shop_v3", json.RawMessage(`{
 "settings":{"number_of_shards":1,"number_of_replicas":0},
 "mappings":{"properties":{"title":{"type":"text","analyzer":"smartcn","index_options":"freqs"}}}}`))
	mustDo("POST", "/shop_v3/_doc/1?refresh=true", map[string]any{"title": "手机屏幕保护膜"})
	code, out := do("POST", "/shop_v3/_search", map[string]any{
		"query": map[string]any{"match_phrase": map[string]any{"title": "手机 屏幕"}},
	})
	var errResp struct {
		Error struct {
			RootCause []struct {
				Reason string `json:"reason"`
			} `json:"root_cause"`
		} `json:"error"`
	}
	json.Unmarshal(out, &errResp)
	fmt.Printf("HTTP %d：%s\n", code, errResp.Error.RootCause[0].Reason)
}
