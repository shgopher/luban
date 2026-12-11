// 45.4 生产层：把同一条请求分别打到 Elasticsearch、OpenSearch、Solr 三个端口上，
// 看哪些地方真的相同、哪些地方一换产品就断。
//
// 只用 Go 标准库（net/http + encoding/json），不引第三方客户端：三款产品的差异
// 恰恰在「客户端也各不相同」这一点上，用各自的官方客户端反而看不清接缝。
//
//	go run .        # 对比：版本 → 分数对账 → 生命周期接口 → kNN → 别名与回退 → 迁移账
//	go run . fail   # 失败路径：字段爆炸、请求打错产品、kNN 少一个开关
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

var (
	esBase   = env("ES_PORT", "9520")
	osBase   = env("OS_PORT", "9521")
	solrBase = env("SOLR_PORT", "9522")
	// 本机测试必须绕开系统代理：环境里配了 http_proxy 时，请求 127.0.0.1 也会被塞进隧道
	client = &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
)

func env(k, def string) string { // 端口从环境变量取，run.sh 会传进来
	if v := os.Getenv(k); v != "" {
		return "http://127.0.0.1:" + v
	}
	return "http://127.0.0.1:" + def
}

// do 发一个请求，返回状态码与原始 body。本机测试要绕开代理，否则会走隧道超时。
// body 传 nil 表示没有请求体；否则按 JSON 编码。
func do(method, url string, body any) (int, string) {
	if body == nil {
		return doBytes(method, url, nil)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return 0, err.Error()
	}
	return doBytes(method, url, b)
}

// doBytes 直接发原始字节：bulk 的 ndjson 不是合法 JSON，不能用编码器过一遍
func doBytes(method, url string, data []byte) (int, string) {
	var r io.Reader
	if data != nil {
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "连不上：" + err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// 从响应里抠一个字段，避免为每种响应写一套结构体
func field(raw string, path ...string) any {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil
	}
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func main() {
	mode := "demo"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	step0Versions()
	if mode == "fail" {
		step4FieldExplosion()
		step5WrongProduct()
		step6KnnSwitch()
		return
	}
	docs := step1SameQuery()
	step2Lifecycle()
	step3Vector()
	step7Alias(docs)
	step8Reconcile(docs)
}

// ---------------- 0. 三款产品先报内核版本 ----------------
func step0Versions() {
	fmt.Println("== 0. 三款产品各自的版本与 Lucene 内核 ==")
	type row struct{ name, ver, lucene string }
	var rows []row
	if _, raw := do("GET", esBase+"/", nil); raw != "" {
		rows = append(rows, row{"Elasticsearch", fmt.Sprint(field(raw, "version", "number")), fmt.Sprint(field(raw, "version", "lucene_version"))})
	}
	if _, raw := do("GET", osBase+"/", nil); raw != "" {
		rows = append(rows, row{"OpenSearch", fmt.Sprint(field(raw, "version", "number")), fmt.Sprint(field(raw, "version", "lucene_version"))})
	}
	if _, raw := do("GET", solrBase+"/solr/admin/info/system?wt=json", nil); raw != "" {
		rows = append(rows, row{"Solr", fmt.Sprint(field(raw, "lucene", "solr-spec-version")), fmt.Sprint(field(raw, "lucene", "lucene-spec-version"))})
	}
	fmt.Printf("%-16s %-10s %-10s\n", "产品", "自身版本", "Lucene")
	for _, r := range rows {
		fmt.Printf("%-16s %-10s %-10s\n", r.name, r.ver, r.lucene)
	}
	fmt.Println()
}

// ---------------- 1. 同一批文档、同一个查询 ----------------
func loadDocs() []map[string]any {
	raw, err := os.ReadFile("../corpus.ndjson")
	if err != nil {
		fmt.Println("读语料失败：", err)
		os.Exit(1)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var d map[string]any
		if err := json.Unmarshal([]byte(line), &d); err == nil {
			out = append(out, d)
		}
	}
	return out
}

func step1SameQuery() []map[string]any {
	docs := loadDocs()
	fmt.Printf("== 1. 同一批 %d 条文档、同一个 mapping、同一段 match 查询 ==\n", len(docs))
	fmt.Println("字段类型：ES/OpenSearch 的 title=text（standard 分词）；Solr 的 title=text_general")
	mapping := map[string]any{
		"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0},
		"mappings": map[string]any{"properties": map[string]any{
			"title": map[string]any{"type": "text"},
			"id":    map[string]any{"type": "integer"},
		}},
	}
	for _, base := range []string{esBase, osBase} {
		do("DELETE", base+"/fp", nil)
		code, raw := do("PUT", base+"/fp", mapping)
		if code != 200 {
			fmt.Printf("  建索引失败 %s → %d %s\n", base, code, raw)
			return docs
		}
		var buf bytes.Buffer
		for _, d := range docs {
			meta, _ := json.Marshal(map[string]any{"index": map[string]any{"_id": fmt.Sprint(d["id"])}})
			body, _ := json.Marshal(d)
			buf.Write(meta)
			buf.WriteString("\n")
			buf.Write(body)
			buf.WriteString("\n")
		}
		_, raw = doBytes("POST", base+"/fp/_bulk?refresh=true", buf.Bytes())
		if fmt.Sprint(field(raw, "errors")) != "false" {
			fmt.Printf("  bulk 有错：%s\n", truncate(raw, 200))
		}
	}
	// Solr 用自己的一套写入接口：__update 收 JSON 数组、要显式 commit
	do("POST", solrBase+"/solr/fp/update", map[string]any{"delete": map[string]any{"query": "*:*"}})
	_, raw := do("POST", solrBase+"/solr/fp/update?commit=true", docs)
	if code := fmt.Sprint(field(raw, "responseHeader", "status")); code != "0" {
		fmt.Printf("  Solr 写入返回 %s\n", code)
	}

	esHits := searchES(esBase)
	osHits := searchES(osBase)
	solrHits := searchSolr()

	fmt.Printf("\n%-6s %-14s %-18s %-14s\n", "文档", "ES 8.15.3", "OpenSearch 2.17.1", "Solr 9.7.0")
	ids := make([]string, 0, len(esHits))
	for id := range esHits {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		fmt.Printf("%-8s %-16.7f %-20.7f %-14.7f\n", id, esHits[id], osHits[id], solrHits[id])
	}
	fmt.Printf("%-8s %-16d %-20d %-14d\n", "命中", len(esHits), len(osHits), len(solrHits))
	fmt.Println()
	return docs
}

func searchES(base string) map[string]float64 {
	q := map[string]any{"size": 10, "query": map[string]any{"match": map[string]any{"title": "phone"}}}
	_, raw := do("POST", base+"/fp/_search", q)
	out := map[string]float64{}
	hits, _ := field(raw, "hits", "hits").([]any)
	for _, h := range hits {
		m, _ := h.(map[string]any)
		out[fmt.Sprint(m["_id"])] = num(m["_score"])
	}
	return out
}

func searchSolr() map[string]float64 {
	_, raw := do("GET", solrBase+"/solr/fp/select?q=title%3Aphone&fl=id,score&rows=10&wt=json", nil)
	out := map[string]float64{}
	docs, _ := field(raw, "response", "docs").([]any)
	for _, d := range docs {
		m, _ := d.(map[string]any)
		out[fmt.Sprint(m["id"])] = num(m["score"])
	}
	return out
}

// ---------------- 2. 生命周期：ILM 与 ISM 是两套接口 ----------------
func step2Lifecycle() {
	fmt.Println("== 2. 同一个运维动作「索引生命周期」，三款产品的接口不是同一个 ==")
	for _, u := range []struct{ name, url string }{
		{"ES      GET /_ilm/status", esBase + "/_ilm/status"},
		{"OS      GET /_ilm/status", osBase + "/_ilm/status"},
		{"OS      GET /_plugins/_ism/policies", osBase + "/_plugins/_ism/policies"},
		{"Solr    GET /_ilm/status", solrBase + "/_ilm/status"},
	} {
		code, raw := do("GET", u.url, nil)
		fmt.Printf("%-38s → %d %s\n", u.name, code, truncate(strings.TrimSpace(raw), 110))
	}
	fmt.Println()
}

// ---------------- 3. 向量检索：字段类型与开关都不同 ----------------
func step3Vector() {
	fmt.Println("== 3. 向量检索：同一个需求，字段类型与前置开关都不一样 ==")
	vecs := [][3]float64{{1, 0, 0}, {0, 1, 0}, {0.9, 0.1, 0}}
	// 同一个意图「找最接近 [0.95,0.05,0] 的两条」，两家的参数名不同：
	// ES 叫 query_vector，OpenSearch 叫 vector。抄错名字不是「没结果」，是 400。
	knnES := map[string]any{"size": 2, "query": map[string]any{"knn": map[string]any{
		"field": "emb", "query_vector": []float64{0.95, 0.05, 0}, "k": 2, "num_candidates": 4}}}
	knnOS := map[string]any{"size": 2, "query": map[string]any{"knn": map[string]any{
		"emb": map[string]any{"vector": []float64{0.95, 0.05, 0}, "k": 2}}}}

	do("DELETE", esBase+"/knn_es", nil)
	code, raw := do("PUT", esBase+"/knn_es", map[string]any{
		"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0},
		"mappings": map[string]any{"properties": map[string]any{
			"title": map[string]any{"type": "text"},
			"emb":   map[string]any{"type": "dense_vector", "dims": 3, "index": true, "similarity": "l2_norm"},
		}}})
	fmt.Printf("ES      dense_vector（index:true, similarity:l2_norm） → %d\n", code)
	if code == 200 {
		for i, v := range vecs {
			do("POST", fmt.Sprintf("%s/knn_es/_doc/%d?refresh=true", esBase, i+1), map[string]any{"title": fmt.Sprintf("d%d", i+1), "emb": v})
		}
		_, raw = do("POST", esBase+"/knn_es/_search", knnES)
		fmt.Printf("ES      knn 查询（参数名 query_vector） → 命中 %d 条，max_score=%.7f\n", len(hitsOf(raw)), topScore(raw))
	}

	// OpenSearch 的字段叫 knn_vector，而且必须先开 index.knn，否则 method 参数被拒
	do("DELETE", osBase+"/knn_os", nil)
	noSwitch := map[string]any{"properties": map[string]any{
		"title": map[string]any{"type": "text"},
		"emb": map[string]any{"type": "knn_vector", "dimension": 3,
			"method": map[string]any{"name": "hnsw", "space_type": "l2", "engine": "lucene"}},
	}}
	code, raw = do("PUT", osBase+"/knn_os", map[string]any{
		"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0},
		"mappings": noSwitch})
	fmt.Printf("OS      knn_vector 但没开 index.knn → %d %s\n", code, truncate(errReason(raw), 96))
	code, _ = do("PUT", osBase+"/knn_os", map[string]any{
		"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0, "index.knn": true},
		"mappings": noSwitch})
	fmt.Printf("OS      knn_vector + index.knn:true → %d\n", code)
	if code == 200 {
		for i, v := range vecs {
			do("POST", fmt.Sprintf("%s/knn_os/_doc/%d?refresh=true", osBase, i+1), map[string]any{"title": fmt.Sprintf("d%d", i+1), "emb": v})
		}
		code, raw = do("POST", osBase+"/knn_os/_search", knnES)
		fmt.Printf("OS      直接发 ES 那段请求（参数名 query_vector）→ %d %s\n", code, truncate(errReason(raw), 96))
		_, raw = do("POST", osBase+"/knn_os/_search", knnOS)
		fmt.Printf("OS      换成自己的写法（参数名 vector）→ 命中 %d 条，max_score=%.7f\n", len(hitsOf(raw)), topScore(raw))
	}
	fmt.Println("Solr    DenseVectorField 又是另一套（查询用 {!knn f=v1 [...]}），本示例未实测")
	fmt.Println()
}

// ---------------- 4. 可退：别名原子切换 ----------------
func step7Alias(docs []map[string]any) {
	fmt.Println("== 5. 可退：换产品/换索引都靠别名做一次原子切换 ==")
	for _, name := range []string{"es", "os"} {
		base := esBase
		if name == "os" {
			base = osBase
		}
		do("DELETE", base+"/fp_v2", nil)
		code, _ := do("PUT", base+"/fp_v2", map[string]any{
			"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0},
			"mappings": map[string]any{"properties": map[string]any{"title": map[string]any{"type": "text"}}}})
		if code != 200 && code != 400 {
			continue
		}
		_, raw := do("POST", base+"/_reindex?wait_for_completion=true&refresh=true", map[string]any{
			"source": map[string]any{"index": "fp"}, "dest": map[string]any{"index": "fp_v2"}})
		created := fmt.Sprint(field(raw, "created"))
		// 应用只认别名 shop，切换只需要一次请求
		do("POST", base+"/_aliases", map[string]any{"actions": []any{
			map[string]any{"add": map[string]any{"index": "fp", "alias": "shop"}}}})
		hitsThroughAlias := func() int {
			_, r := do("POST", base+"/shop/_search", map[string]any{"size": 0,
				"query": map[string]any{"match": map[string]any{"title": "phone"}}})
			return int(num(field(r, "hits", "total", "value")))
		}
		before := hitsThroughAlias()
		do("POST", base+"/_aliases", map[string]any{"actions": []any{
			map[string]any{"remove": map[string]any{"index": "fp", "alias": "shop"}},
			map[string]any{"add": map[string]any{"index": "fp_v2", "alias": "shop"}}}})
		after := hitsThroughAlias()
		fmt.Printf("%-3s _reindex created=%s；别名 shop 命中数 切前 %d / 切后 %d\n", strings.ToUpper(name), created, before, after)
	}
	fmt.Println()
}

// ---------------- 5. 对账：分数能不能跨产品比 ----------------
func step8Reconcile(docs []map[string]any) {
	fmt.Println("== 6. 对账：三款产品的分数能不能互相搬 ==")
	es := searchES(esBase)
	os := searchES(osBase)
	solr := searchSolr()
	var maxSame, minRatio, maxRatio float64 = 0, 1e9, 0
	first := true
	for id, v := range es {
		if d := abs(v - os[id]); d > maxSame {
			maxSame = d
		}
		r := solr[id] / v
		if first {
			minRatio, maxRatio, first = r, r, false
		}
		if r < minRatio {
			minRatio = r
		}
		if r > maxRatio {
			maxRatio = r
		}
	}
	fmt.Printf("ES 与 OpenSearch 的最大逐位差：%.9f（同一内核、同一 Lucene 版本，应当为 0）\n", maxSame)
	fmt.Printf("Solr ÷ ES 的比值范围：[%.6f, %.6f]（恒为常数 → 排序一致、绝对值不可比）\n", minRatio, maxRatio)
	fmt.Println("结论：换产品时，离线评估的「排序指标」可以搬，写死的「分数阈值」不可以搬。")
	fmt.Println()
}

func hitsOf(raw string) []any {
	h, _ := field(raw, "hits", "hits").([]any)
	return h
}

func topScore(raw string) float64 { return num(field(raw, "hits", "max_score")) }

func errReason(raw string) string {
	if r := field(raw, "error", "reason"); r != nil {
		return fmt.Sprint(r)
	}
	return truncate(raw, 120)
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// ---------------- 失败路径 ----------------
func step4FieldExplosion() {
	fmt.Println("== 4-1. 失败路径：自动 mapping + 动态字段名 → 两产品同一个 1000 上限 ==")
	for _, p := range []struct{ name, base string }{{"ES", esBase}, {"OS", osBase}} {
		do("DELETE", p.base+"/expl", nil)
		do("PUT", p.base+"/expl", map[string]any{"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0}})
		for d := 0; d < 30; d++ {
			body := map[string]any{}
			for i := 0; i < 40; i++ {
				body[fmt.Sprintf("attr_%d_%d", d, i)] = i
			}
			code, raw := do("POST", p.base+"/expl/_doc", body)
			if code >= 400 {
				fmt.Printf("%-3s 第 %d 篇（字段累计 %d）→ %d %s\n", p.name, d+1, d*40, code, errReason(raw))
				break
			}
		}
	}
	fmt.Println()
}

func step5WrongProduct() {
	fmt.Println("== 4-2. 失败路径：把 ES 的请求原样打到 Solr ==")
	for _, u := range []struct{ name, method, url string }{
		{"POST /fp/_search（ES 的查询接口）", "POST", solrBase + "/fp/_search"},
		{"GET  /fp/_cluster/health（ES 的健康接口）", "GET", solrBase + "/fp/_cluster/health"},
		{"GET  /solr/fp/select?q=title:phone（Solr 自己的）", "GET", solrBase + "/solr/fp/select?q=title%3Aphone&fl=id&rows=2&wt=json"},
	} {
		code, raw := do(u.method, u.url, map[string]any{})
		fmt.Printf("%-52s → %d %s\n", u.name, code, truncate(strings.TrimSpace(raw), 90))
	}
	fmt.Println()
}

func step6KnnSwitch() {
	fmt.Println("== 4-3. 失败路径：从 OpenSearch 顺手抄 ES 的 kNN 写法 ==")
	do("DELETE", osBase+"/knn_wrong", nil)
	code, raw := do("PUT", osBase+"/knn_wrong", map[string]any{
		"mappings": map[string]any{"properties": map[string]any{
			"emb": map[string]any{"type": "dense_vector", "dims": 3, "index": true}}}})
	fmt.Printf("OS 上写 ES 的 dense_vector → %d %s\n", code, truncate(errReason(raw), 110))
	fmt.Println()
}
