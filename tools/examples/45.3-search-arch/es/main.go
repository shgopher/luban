package main

// 45.3 生产层：在一个真实的两节点 Elasticsearch 8.15.3 集群上，把「分片数 / 副本数 /
// refresh 间隔」这三个数字的实际代价跑出来。
//
// 依赖 ./run.sh up 起好的集群（node-a 在 9231，node-b 在 9232）。
//
// 八步：环境 → 建索引看落点 → 灌数据量实测每文档字节 → 分片数改不动（400）与正确改法
//       → refresh 1s vs 30s → 副本 0 vs 1 的写代价 → 扇出 1 vs 12 → 失败路径与可退
//
// -mode=failover 系列由 run.sh failover 调用：kill（停之前）→ down（停之后）→ recover（重启后）。

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	base  = envOr("ES_URL", "http://127.0.0.1:9231")
	mode  = flag.String("mode", "demo", "demo | kill | down | recover")
	httpC = &http.Client{Timeout: 120 * time.Second}
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---------- HTTP ----------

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
		if strings.Contains(path, "_bulk") {
			q.Header.Set("Content-Type", "application/x-ndjson")
		} else {
			q.Header.Set("Content-Type", "application/json")
		}
	}
	resp, err := httpC.Do(q)
	if err != nil {
		// 节点全挂时不要让整个程序崩掉：把错误当结果返回
		return 0, err.Error()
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

// cat 接口的 JSON 输出：数组套 map，值可能是字符串、数字或 null
func cat(path string) []map[string]interface{} {
	code, out := req("GET", path, "")
	if code >= 300 {
		return nil
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		panic("解析 cat 输出失败：" + out)
	}
	return rows
}

func field(row map[string]interface{}, k string) string {
	if v, ok := row[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return "-"
}

// "12.3mb" / "812b" / "1.1gb" → 字节数
func toBytes(s string) float64 {
	s = strings.TrimSpace(strings.ToLower(s))
	mult := 1.0
	for _, u := range []struct {
		suf string
		m   float64
	}{{"kb", 1024}, {"mb", 1024 * 1024}, {"gb", 1024 * 1024 * 1024}, {"tb", 1024 * 1024 * 1024 * 1024}} {
		if strings.HasSuffix(s, u.suf) {
			mult = u.m
			s = strings.TrimSuffix(s, u.suf)
			break
		}
	}
	if strings.HasSuffix(s, "b") {
		s = strings.TrimSuffix(s, "b")
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f * mult
}

// ---------- 数据 ----------

type product struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Category string `json:"category"`
	Price    int    `json:"price"`
	Created  string `json:"created"`
}

var words = []string{"手机", "屏幕", "维修", "电池", "保护膜", "教程", "原装", "拆机",
	"笔记本", "键盘", "散热", "风扇", "相机", "镜头", "脚架", "存储卡",
	"耳机", "降噪", "线材", "充电器", "手环", "表带", "音箱", "麦克风"}

func genDocs(n int) []product {
	docs := make([]product, 0, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		title := words[i%len(words)] + words[(i*7+3)%len(words)] + words[(i*13+5)%len(words)]
		body := strings.Join([]string{
			words[(i*3)%len(words)], words[(i*5+1)%len(words)], words[(i*11+2)%len(words)],
			words[(i*17+4)%len(words)], words[(i*19+6)%len(words)], words[(i*23+8)%len(words)],
		}, " ")
		docs = append(docs, product{
			ID:       i,
			Title:    title,
			Body:     body,
			Category: "cat" + strconv.Itoa(i%8),
			Price:    100 + i%900,
			Created:  base.AddDate(0, 0, -(i % 365)).Format("2006-01-02"),
		})
	}
	return docs
}

const mapping = `{
  "settings": {"number_of_shards": %d, "number_of_replicas": %d, "refresh_interval": "%s"},
  "mappings": {"properties": {
    "id":       {"type": "long"},
    "title":    {"type": "text"},
    "body":     {"type": "text"},
    "category": {"type": "keyword"},
    "price":    {"type": "integer"},
    "created":  {"type": "date"}
  }}
}`

func recreate(index string, shards, replicas int, refresh string) {
	req("DELETE", "/"+index, "")
	must("PUT", "/"+index, fmt.Sprintf(mapping, shards, replicas, refresh))
}

// 批量灌数据，返回耗时
func bulk(index string, docs []product, batch int) time.Duration {
	start := time.Now()
	for i := 0; i < len(docs); i += batch {
		end := i + batch
		if end > len(docs) {
			end = len(docs)
		}
		var sb strings.Builder
		for _, d := range docs[i:end] {
			b, _ := json.Marshal(d)
			sb.WriteString(`{"index":{"_index":"` + index + `"}}` + "\n")
			sb.Write(b)
			sb.WriteString("\n")
		}
		out := must("POST", "/_bulk?refresh=false", sb.String())
		if strings.Contains(out, `"errors":true`) {
			panic("bulk 有错误：" + out[:min(600, len(out))])
		}
	}
	return time.Since(start)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func countOf(index string) int {
	out := must("GET", "/"+index+"/_count", "")
	var v struct {
		Count int `json:"count"`
	}
	json.Unmarshal([]byte(out), &v)
	return v.Count
}

func indexedBytes(index string) float64 {
	rows := cat("/_cat/indices/" + index + "?format=json&h=pri.store.size")
	if len(rows) == 0 {
		return 0
	}
	return toBytes(field(rows[0], "pri.store.size"))
}

func segmentRows(index string) []map[string]interface{} {
	return cat("/_cat/segments/" + index + "?format=json&h=shard,segment,docs.count,size&s=shard")
}

func mergeStats() (int, int64) {
	// URL 用单数 merge，返回的 JSON 字段却是复数 merges —— 别按 URL 猜字段名
	out := must("GET", "/_nodes/stats/indices/merge", "")
	var v struct {
		Nodes map[string]struct {
			Indices struct {
				Merges struct { // 注意是 merges（复数），不是 merge
					Total     int   `json:"total"`
					TotalTime int64 `json:"total_time_in_millis"`
				} `json:"merges"`
			} `json:"indices"`
		} `json:"nodes"`
	}
	json.Unmarshal([]byte(out), &v)
	total, ms := 0, int64(0)
	for _, n := range v.Nodes {
		total += n.Indices.Merges.Total
		ms += n.Indices.Merges.TotalTime
	}
	return total, ms
}

// 集群没主的时候 /_cluster/health 会回 503，这里不能 panic：故障演练要的就是这个 503
func health() (status string, nodes int, why string) {
	code, out := req("GET", "/_cluster/health", "")
	if code >= 300 {
		return fmt.Sprintf("unavailable(HTTP %d)", code), -1, oneLine(out)
	}
	var v struct {
		Status string `json:"status"`
		Nodes  int    `json:"number_of_nodes"`
	}
	json.Unmarshal([]byte(out), &v)
	return v.Status, v.Nodes, ""
}

func shardState(index string) (pri, rep, unassigned int) {
	for _, r := range cat("/_cat/shards/" + index + "?format=json&h=shard,prirep,state,node") {
		if field(r, "prirep") == "p" {
			pri++
		} else {
			rep++
		}
		if field(r, "state") != "STARTED" {
			unassigned++
		}
	}
	return
}

// 返回 p50 与 p90：`took` 里偶发一次 GC 或段合并的抖动会把平均值带偏，中位数更稳
func avgTook(index, body string, runs int) (float64, float64, float64) {
	tooks := make([]float64, 0, runs)
	wall0 := time.Now()
	for i := 0; i < runs; i++ {
		out := must("POST", "/"+index+"/_search?request_cache=false", body)
		var v struct {
			Took int `json:"took"`
		}
		json.Unmarshal([]byte(out), &v)
		tooks = append(tooks, float64(v.Took))
	}
	sort.Float64s(tooks)
	pick := func(q float64) float64 {
		i := int(q * float64(len(tooks)-1))
		return tooks[i]
	}
	// took 只有 1ms 精度，再给一个客户端墙钟平均（含网络与调度），小数值也能看出差别
	wall := float64(time.Since(wall0).Microseconds()) / 1000 / float64(runs)
	return pick(0.5), pick(0.9), wall
}

// 主存储与含副本的总存储，直接读 _stats/store 的字节数（cat 的 size 是四舍五入过的字符串）
func storeBytes(index string) (prim, total float64) {
	out := must("GET", "/"+index+"/_stats/store", "")
	var v struct {
		Indices map[string]struct {
			Primaries struct {
				Store struct {
					SizeInBytes float64 `json:"size_in_bytes"`
				} `json:"store"`
			} `json:"primaries"`
			Total struct {
				Store struct {
					SizeInBytes float64 `json:"size_in_bytes"`
				} `json:"store"`
			} `json:"total"`
		} `json:"indices"`
	}
	json.Unmarshal([]byte(out), &v)
	for _, ix := range v.Indices {
		return ix.Primaries.Store.SizeInBytes, ix.Total.Store.SizeInBytes
	}
	return 0, 0
}

// store 统计是异步更新的：刚 flush 完读可能读到 0 或旧值。连读三次取最大值
// （合并只会让存储变小，不会变大，所以取最大值是安全的）
func waitStore(index string) (prim, total float64) {
	for i := 0; i < 10; i++ {
		p, t := storeBytes(index)
		if p > prim {
			prim = p
		}
		if t > total {
			total = t
		}
		time.Sleep(2 * time.Second)
	}
	return
}

func human(b float64) string {
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GB", b/1024/1024/1024)
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", b/1024/1024)
	case b >= 1024:
		return fmt.Sprintf("%.1f KB", b/1024)
	}
	return fmt.Sprintf("%.0f B", b)
}

// 一条文档序列化后的真实字节数（不是索引落盘大小）
func rawDocBytes(d product) int {
	b, _ := json.Marshal(d)
	return len(b)
}

func hr(title string) { fmt.Printf("\n== %s ==\n", title) }

func main() {
	flag.Parse()
	switch *mode {
	case "demo":
		demo()
	case "kill":
		st, n, _ := health()
		fmt.Printf("停之前：health=%s nodes=%d\n", st, n)
		pri, rep, un := shardState("shop_v1")
		fmt.Printf("shop_v1 分片：主 %d / 副本 %d / 未分配 %d\n", pri, rep, un)
		_, v := search("shop_v1", `{"size":3,"track_total_hits":true,"query":{"match":{"title":"手机"}}}`)
		fmt.Printf("停之前：一次搜索命中 %d 条\n", v.Hits.Total.Value)
	case "down":
		time.Sleep(3 * time.Second)
		st, n, why := health()
		fmt.Printf("停之后：health=%s nodes=%d（yellow = 副本缺席、主分片还在）\n", st, n)
		if why != "" {
			fmt.Printf("  原因：%s\n", why)
		}
		for _, r := range cat("/_cat/shards/shop_v1?format=json&h=shard,prirep,state,node&s=shard") {
			fmt.Printf("  shard=%s prirep=%s state=%-9s node=%s\n",
				field(r, "shard"), field(r, "prirep"), field(r, "state"), field(r, "node"))
		}
		// 主分片还在，所以搜索照样出结果——这正是「副本买的是可用性，不是写入能力」
		code, v := search("shop_v1", `{"size":3,"track_total_hits":true,"query":{"match":{"title":"手机"}}}`)
		fmt.Printf("停之后：有副本的 shop_v1，同一条搜索 HTTP %d，命中 %d 条（前三条 _id=%v）\n",
			code, v.Hits.Total.Value, firstIDs(v))
		// 同一个集群里，副本=0 的索引会直接缺一个分片：整体 health 也会被它拖成 red
		fmt.Printf("%-10s %-8s %-8s %s\n", "索引", "health", "pri/rep", "docs")
		for _, r := range cat("/_cat/indices?format=json&h=index,health,pri,rep,docs.count&s=index") {
			fmt.Printf("%-10s %-8s %-8s %s\n", field(r, "index"), field(r, "health"),
				field(r, "pri")+"/"+field(r, "rep"), field(r, "docs.count"))
		}
		code, out := req("POST", "/fan12/_search?request_cache=false", `{"size":2,"track_total_hits":true,"query":{"match_all":{}}}`)
		var shardInfo struct {
			Underscores struct {
				Total      int `json:"total"`
				Successful int `json:"successful"`
				Failed     int `json:"failed"`
			} `json:"_shards"`
		}
		json.Unmarshal([]byte(out), &shardInfo)
		var fv searchResp
		json.Unmarshal([]byte(out), &fv)
		fmt.Printf("停之后：副本=0 的 fan12，索然 HTTP %d，_shards total=%d successful=%d failed=%d，命中 %d 条\n",
			code, shardInfo.Underscores.Total, shardInfo.Underscores.Successful, shardInfo.Underscores.Failed,
			fv.Hits.Total.Value)
		fmt.Printf("停之后：不带 routing 写一条 → HTTP %d\n", writeOne("shop_v1", "after-node-b-down"))
		fmt.Printf("停之后：带 routing=0 写一条 → HTTP %d\n", writeOneWithRouting("shop_v1", "route-check", "0"))
	case "quorum":
		for _, i := range []int{1, 2, 3} {
			st, n, why := health()
			fmt.Printf("第 %d 次检查：health=%s nodes=%d %s\n", i, st, n, why)
			if i < 3 {
				time.Sleep(3 * time.Second)
			}
		}
		code, out := req("POST", "/shop_v1/_search?request_cache=false",
			`{"size":1,"track_total_hits":true,"query":{"match_all":{}}}`)
		var q struct {
			Underscores struct {
				Total      int `json:"total"`
				Successful int `json:"successful"`
				Failed     int `json:"failed"`
			} `json:"_shards"`
		}
		json.Unmarshal([]byte(out), &q)
		var v searchResp
		json.Unmarshal([]byte(out), &v)
		fmt.Printf("此时搜索：HTTP %d，命中 %d 条，_shards total=%d successful=%d failed=%d\n",
			code, v.Hits.Total.Value, q.Underscores.Total, q.Underscores.Successful, q.Underscores.Failed)
		code, out = req("PUT", "/shop_v1/_doc/quorum-test", `{"title":"没主的时候写","category":"cat1"}`)
		fmt.Printf("此时写入：HTTP %d %s\n", code, oneLine(out))
	case "recover":
		for i := 1; i <= 30; i++ {
			st, n, why := health()
			pri, rep, un := shardState("shop_v1")
			fmt.Printf("第 %2d 次检查：health=%s nodes=%d 主 %d / 副本 %d / 未分配 %d %s\n", i, st, n, pri, rep, un, why)
			if st == "green" {
				return
			}
			time.Sleep(2 * time.Second)
		}
		fmt.Println("60 秒内没回到 green，去 _cluster/allocation/explain 看原因")
	}
}

type searchResp struct {
	Hits struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		Hits []struct {
			ID string `json:"_id"`
		} `json:"hits"`
	} `json:"hits"`
}

func search(index, body string) (int, searchResp) {
	code, out := req("POST", "/"+index+"/_search?request_cache=false", body)
	var v searchResp
	json.Unmarshal([]byte(out), &v)
	return code, v
}

func firstIDs(v searchResp) []string {
	ids := []string{}
	for _, h := range v.Hits.Hits {
		ids = append(ids, h.ID)
	}
	return ids
}

func writeOne(index, id string) int {
	code, _ := req("PUT", "/"+index+"/_doc/"+id, `{"title":"单节点写测试","body":"x","category":"cat1","price":1,"created":"2026-12-11"}`)
	return code
}

func writeOneWithRouting(index, id, routing string) int {
	code, _ := req("PUT", "/"+index+"/_doc/"+id+"?routing="+routing, `{"title":"带路由写测试","body":"x","category":"cat1","price":1,"created":"2026-12-11"}`)
	return code
}
