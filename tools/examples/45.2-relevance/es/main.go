package main

// 45.2 生产层：在真实 Elasticsearch 上把相关性排序跑一遍。
// 依赖 ./run.sh up 起好的 ES（默认 http://127.0.0.1:9220）。
//
// 八步：环境 → 建索引（自定义 BM25）→ 灌数据 → 默认打分与 _explain 对账
//       → 字段权重 → 业务权重与失败路径 → 时间衰减 → 可退（reindex + 别名）
//
// 语料来自 ../code/corpus.json，与原理层完全同源，所以两层的分数能逐位对上。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type corpusDoc struct {
	ID          int      `json:"id"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	TitleTerms  []string `json:"title_terms"`
	BodyTerms   []string `json:"body_terms"`
	Sales       int      `json:"sales"`
	PublishDate string   `json:"publish_date"`
	Relevance   int      `json:"relevance"`
}

var (
	base  = envOr("ES_URL", "http://127.0.0.1:9220")
	index = "shop_rank"
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func req(method, path, body string) (int, string) {
	var r io.Reader
	if body != "" {
		r = bytes.NewReader([]byte(body))
	}
	q, err := http.NewRequest(method, base+path, r)
	if err != nil {
		panic(err)
	}
	if body != "" {
		if strings.HasSuffix(path, "_bulk") {
			q.Header.Set("Content-Type", "application/x-ndjson")
		} else {
			q.Header.Set("Content-Type", "application/json")
		}
	}
	resp, err := http.DefaultClient.Do(q)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func must(method, path, body string) string {
	code, out := req(method, path, body)
	if code >= 300 {
		panic(fmt.Sprintf("%s %s → %d\n%s", method, path, code, out))
	}
	return out
}

func pretty(s string) string {
	var v interface{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

type hit struct {
	ID     string                 `json:"_id"`
	Score  float64                `json:"_score"`
	Source map[string]interface{} `json:"_source"`
}

// explainNode：_explain 的输出是一棵任意深度的树，值与描述成对出现
type explainNode struct {
	Value       float64       `json:"value"`
	Description string        `json:"description"`
	Details     []explainNode `json:"details"`
}

type searchResp struct {
	Hits struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		MaxScore float64 `json:"max_score"`
		Hits     []hit   `json:"hits"`
	} `json:"hits"`
}

func search(dsl string) searchResp {
	out := must("POST", "/"+index+"/_search", dsl)
	var r searchResp
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		panic(fmt.Sprintf("%v\n%s", err, out))
	}
	return r
}

func show(label, dsl string) searchResp {
	r := search(dsl)
	fmt.Printf("%s 命中 %d 条\n", label, r.Hits.Total.Value)
	for _, h := range r.Hits.Hits {
		title, _ := h.Source["title"].(string)
		fmt.Printf("   _id=%-3s _score=%-10.5f %s\n", h.ID, h.Score, title)
	}
	return r
}

func main() {
	raw, err := os.ReadFile("../code/corpus.json")
	if err != nil {
		panic(err)
	}
	var docs []corpusDoc
	if err := json.Unmarshal(raw, &docs); err != nil {
		panic(err)
	}

	// ---------- 1. 环境 ----------
	fmt.Println("== 1. 环境 ==")
	root := must("GET", "/", "")
	var info struct {
		Version struct {
			Number        string `json:"number"`
			LuceneVersion string `json:"lucene_version"`
			BuildFlavor   string `json:"build_flavor"`
		} `json:"version"`
	}
	json.Unmarshal([]byte(root), &info)
	health := must("GET", "/_cluster/health", "")
	var h struct {
		Status string `json:"status"`
	}
	json.Unmarshal([]byte(health), &h)
	fmt.Printf("Elasticsearch %s（Lucene %s，%s），集群状态：%s\n",
		info.Version.Number, info.Version.LuceneVersion, info.Version.BuildFlavor, h.Status)
	fmt.Println("插件：" + strings.TrimSpace(must("GET", "/_cat/plugins?h=component", "")))

	// ---------- 2. 建索引：把 BM25 参数钉在 settings 里 ----------
	fmt.Println("\n== 2. 建索引 shop_rank：similarity 显式写死 k1/b ==")
	req("DELETE", "/"+index, "")
	mapping := `{
	  "settings":{"number_of_shards":1,"number_of_replicas":0,
	    "similarity":{"my_bm25":{"type":"BM25","k1":1.2,"b":0.75}}},
	  "mappings":{"properties":{
	    "title":{"type":"text","analyzer":"smartcn","similarity":"my_bm25"},
	    "body":{"type":"text","analyzer":"smartcn","similarity":"my_bm25"},
	    "sales":{"type":"integer"},
	    "publish_date":{"type":"date"}}}}`
	must("PUT", "/"+index, mapping)
	settings := must("GET", "/"+index+"/_settings", "")
	var st map[string]struct {
		Settings struct {
			Index struct {
				Similarity map[string]map[string]string `json:"similarity"`
			} `json:"index"`
		} `json:"settings"`
	}
	json.Unmarshal([]byte(settings), &st)
	for name, def := range st[index].Settings.Index.Similarity {
		fmt.Printf("similarity %s = %v\n", name, def)
	}

	// ---------- 3. 灌数据 ----------
	fmt.Println("\n== 3. 灌入 13 条文档（与原理层同源）==")
	var bulk strings.Builder
	for _, d := range docs {
		bulk.WriteString(fmt.Sprintf(`{"index":{"_id":"%d"}}`+"\n", d.ID))
		row, _ := json.Marshal(map[string]interface{}{
			"title": d.Title, "body": d.Body, "sales": d.Sales, "publish_date": d.PublishDate,
		})
		bulk.Write(row)
		bulk.WriteString("\n")
	}
	must("POST", "/"+index+"/_bulk?refresh=true", bulk.String())
	cnt := must("GET", "/"+index+"/_count", "")
	var c struct {
		Count int `json:"count"`
	}
	json.Unmarshal([]byte(cnt), &c)
	fmt.Printf("_count = %d\n", c.Count)

	// ---------- 4. 默认打分 + _explain 对账 ----------
	fmt.Println("\n== 4. 默认 BM25 打分（title 字段）==")
	show("match title=手机 屏幕：", `{"query":{"match":{"title":"手机 屏幕"}},"size":13,"_source":["title"]}`)

	fmt.Println("\n_explain doc2（逐项拆开，和原理层第 2 步对账）==")
	ex := must("POST", "/"+index+"/_explain/2", `{"query":{"match":{"title":"手机 屏幕"}}}`)
	var exResp struct {
		Matched     bool          `json:"matched"`
		Explanation explainNode   `json:"explanation"`
	}
	json.Unmarshal([]byte(ex), &exResp)
	fmt.Printf("matched=%v 总分=%.8f\n", exResp.Matched, exResp.Explanation.Value)
	for _, d := range exResp.Explanation.Details {
		fmt.Printf("  %-46s %.8f\n", d.Description, d.Value)
		for _, sub := range d.Details {
			fmt.Printf("      %-42s %.8f\n", sub.Description, sub.Value)
			for _, leaf := range sub.Details {
				fmt.Printf("          %-38s %.8f\n", leaf.Description, leaf.Value)
				for _, l4 := range leaf.Details {
					fmt.Printf("              %-34s %.8f\n", l4.Description, l4.Value)
				}
			}
		}
	}

	// ---------- 5. 字段权重 ----------
	fmt.Println("\n== 5. 字段权重：title^3 > body ==")
	show("multi_match title^3 + body：",
		`{"query":{"multi_match":{"query":"手机 屏幕","fields":["title^3","body"]}},"size":13,"_source":["title"]}`)

	// ---------- 6. 业务权重 + 失败路径 ----------
	fmt.Println("\n== 6. 业务权重：BM25 × log1p(销量) ==")
	show("function_score log1p(sales)：",
		`{"query":{"function_score":{"query":{"match":{"title":"手机 屏幕"}},
		  "field_value_factor":{"field":"sales","factor":1.0,"modifier":"log1p","missing":1}}},
		  "size":13,"_source":["title","sales"]}`)

	fmt.Println("\n失败路径 1：把销量为 0 的文档用 log 修饰器 → -Infinity")
	code, out := req("POST", "/"+index+"/_search", `{"query":{"function_score":{"query":{"match":{"title":"手机 屏幕"}},
	  "field_value_factor":{"field":"sales","modifier":"log","missing":0}}},"size":3}`)
	fmt.Printf("HTTP %d\n%s\n", code, errLine(out))
	fmt.Println("对照：同一个查询把 modifier 换成 log1p 就正常（上面第 6 步已经跑过）。")

	fmt.Println("\n失败路径 2：script_score 返回负分")
	code, out = req("POST", "/"+index+"/_search", `{"query":{"script_score":{"query":{"match":{"title":"手机"}},
	  "script":{"source":"return -1.0 * _score;"}}},"size":2}`)
	fmt.Printf("HTTP %d\n%s\n", code, errLine(out))

	fmt.Println("\n失败路径 3：想在线改 k1（已开着的索引）")
	code, out = req("PUT", "/"+index+"/_settings", `{"index":{"similarity.my_bm25.k1":2.0}}`)
	fmt.Printf("HTTP %d\n%s\n", code, errLine(out))

	// ---------- 7. 时间衰减 ----------
	fmt.Println("\n== 7. 时间衰减：gauss(publish_date) ==")
	show("function_score gauss 时间衰减：",
		`{"query":{"function_score":{"query":{"match":{"title":"手机 屏幕"}},
		  "functions":[{"gauss":{"publish_date":{"origin":"now","scale":"90d","offset":"0d","decay":0.5}}}],"score_mode":"multiply"}},
		  "size":13,"_source":["title","publish_date"]}`)

	// ---------- 8. 可退：换 k1 要新索引 + reindex + 别名 ----------
	fmt.Println("\n== 8. 换参数：shop_rank_v2（k1=2.0, b=0.3）+ _reindex + 别名原子切换 ==")
	mapping2 := strings.Replace(mapping, `"k1":1.2,"b":0.75`, `"k1":2.0,"b":0.3`, 1)
	req("DELETE", "/"+index+"_v2", "")
	must("PUT", "/"+index+"_v2", mapping2)
	re := must("POST", "/_reindex?refresh=true",
		fmt.Sprintf(`{"source":{"index":"%s"},"dest":{"index":"%s_v2"}}`, index, index))
	var reResp struct {
		Total   int `json:"total"`
		Created int `json:"created"`
	}
	json.Unmarshal([]byte(re), &reResp)
	fmt.Printf("_reindex：%d/%d 条\n", reResp.Created, reResp.Total)
	must("POST", "/_aliases", fmt.Sprintf(`{"actions":[
	  {"remove":{"index":"%s","alias":"shop"}},
	  {"add":{"index":"%s_v2","alias":"shop"}}]}`, index, index))
	fmt.Println("别名 shop → shop_rank_v2（应用只认别名）")

	old := search(`{"query":{"match":{"title":"手机 屏幕"}},"size":13,"_source":["title"]}`)
	fmt.Printf("\nk1=1.2 b=0.75（旧索引）全 13 条：\n")
	for _, hh := range old.Hits.Hits {
		t, _ := hh.Source["title"].(string)
		fmt.Printf("   _id=%-3s %.5f %s\n", hh.ID, hh.Score, t)
	}
	aliasOut := must("POST", "/shop/_search", `{"query":{"match":{"title":"手机 屏幕"}},"size":13,"_source":["title"]}`)
	var newR searchResp
	json.Unmarshal([]byte(aliasOut), &newR)
	fmt.Printf("k1=2.0 b=0.3（新索引，走别名）全 13 条：\n")
	for _, hh := range newR.Hits.Hits {
		t, _ := hh.Source["title"].(string)
		fmt.Printf("   _id=%-3s %.5f %s\n", hh.ID, hh.Score, t)
	}
	fmt.Println("\n可退：把 _aliases 反过来再发一次，秒回旧参数；参数对比用 _settings 确认。")
	fmt.Println("（收尾：./run.sh down 停 ES）")
}

func errLine(s string) string {
	// ES 的失败有两种形状：顶层 error.reason，和 search_phase_execution_exception 的 failed_shards
	var e struct {
		Error struct {
			Reason       string `json:"reason"`
			FailedShards []struct {
				Reason struct {
					Reason string `json:"reason"`
				} `json:"reason"`
			} `json:"failed_shards"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(s), &e); err == nil {
		if len(e.Error.FailedShards) > 0 && e.Error.FailedShards[0].Reason.Reason != "" {
			return "  " + e.Error.FailedShards[0].Reason.Reason
		}
		if e.Error.Reason != "" {
			return "  " + e.Error.Reason
		}
	}
	return "  " + s
}
