package main

// demo()：生产层八步。数字全部是本机 8.15.3 真实跑出来的，正文引用的就是这里的输出。

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func waitGreen(index string) {
	for i := 0; i < 30; i++ {
		code, _ := req("GET", "/_cluster/health/"+index+"?wait_for_status=green&timeout=30s", "")
		_, _, un := shardState(index)
		if code < 300 && un == 0 {
			return
		}
		time.Sleep(time.Second)
	}
	fmt.Printf("  ⚠ %s 没在 30 秒内全绿，继续跑（后面会看到未分配的分片）\n", index)
}

func settingOf(index, key string) string {
	out := must("GET", "/"+index+"/_settings?include_defaults=false", "")
	var v map[string]struct {
		Settings struct {
			Index map[string]interface{} `json:"index"`
		} `json:"settings"`
	}
	json.Unmarshal([]byte(out), &v)
	if val, ok := v[index].Settings.Index[key]; ok {
		return fmt.Sprint(val)
	}
	return "-"
}

func catLine(index string) string {
	rows := cat("/_cat/indices/" + index + "?format=json&h=index,pri,rep,docs.count,store.size,pri.store.size")
	if len(rows) == 0 {
		return index + "（不存在）"
	}
	r := rows[0]
	return fmt.Sprintf("%-8s pri=%s rep=%s docs=%s store=%s pri.store=%s",
		field(r, "index"), field(r, "pri"), field(r, "rep"),
		field(r, "docs.count"), field(r, "store.size"), field(r, "pri.store.size"))
}

// 按固定节奏写 N 批，让 refresh 有机会真的发生（一次性 bulk 太快，测不出 refresh 的差别）
func pacedWrite(index string, docs []product, batch int, every time.Duration) time.Duration {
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
		must("POST", "/_bulk?refresh=false", sb.String())
		time.Sleep(every)
	}
	return time.Since(start)
}

func demo() {
	// ---------- 0 ----------
	hr("0. 环境：三个节点、各自数据目录")
	var ver struct {
		Version struct {
			Number         string `json:"number"`
			LuceneVersion  string `json:"lucene_version"`
			BuildFlavor    string `json:"build_flavor"`
			BuildHash      string `json:"build_hash"`
			BundledJDK     string `json:"bundled_jdk"`
			MinimumVersion string `json:"minimum_index_compatibility_version"`
		} `json:"version"`
	}
	json.Unmarshal([]byte(must("GET", "/", "")), &ver)
	st, n, _ := health()
	fmt.Printf("Elasticsearch %s（Lucene %s，%s），集群 health=%s，节点数=%d\n",
		ver.Version.Number, ver.Version.LuceneVersion, ver.Version.BuildFlavor, st, n)
	fmt.Printf("%-8s %-20s %-8s %s\n", "name", "http_address", "role", "heap.max")
	for _, r := range cat("/_cat/nodes?format=json&h=name,http_address,node.role,heap.max&s=name") {
		fmt.Printf("%-8s %-20s %-8s %s\n", field(r, "name"), field(r, "http_address"),
			field(r, "node.role"), field(r, "heap.max"))
	}
	// 本机磁盘常年高水位；不关掉，副本会因水位线拒绝分配（这是真实生产里最常见的 yellow 来源）
	must("PUT", "/_cluster/settings",
		`{"persistent":{"cluster.routing.allocation.disk.threshold_enabled":false}}`)
	fmt.Println("已关闭磁盘水位线（只为本机实验；生产上要靠清磁盘，不是关水位线）")

	// ---------- 1 ----------
	hr("1. 建索引 shop_v1：3 主分片 × 1 副本，refresh 1s")
	recreate("shop_v1", 3, 1, "1s")
	waitGreen("shop_v1")
	req("POST", "/_aliases", `{"actions":[{"add":{"index":"shop_v1","alias":"shop"}}]}`)
	fmt.Printf("读回 settings：number_of_shards=%s number_of_replicas=%s refresh_interval=%s\n",
		settingOf("shop_v1", "number_of_shards"), settingOf("shop_v1", "number_of_replicas"),
		settingOf("shop_v1", "refresh_interval"))
	fmt.Printf("%-7s %-8s %-10s %s\n", "shard", "pri/rep", "state", "node")
	for _, r := range cat("/_cat/shards/shop_v1?format=json&h=shard,prirep,state,node&s=shard") {
		fmt.Printf("%-7s %-8s %-10s %s\n", field(r, "shard"), field(r, "prirep"),
			field(r, "state"), field(r, "node"))
	}

	// ---------- 2 ----------
	hr("2. 灌 60000 条，量出「每文档真实占多少字节」")
	docs := genDocs(60000)
	d := bulk("shop_v1", docs, 1000)
	must("POST", "/shop_v1/_refresh", "")
	time.Sleep(2 * time.Second)
	must("POST", "/shop_v1/_flush", "")
	num := countOf("shop_v1")
	rawPrim, _ := waitStore("shop_v1")
	rawSegs := len(segmentRows("shop_v1"))
	fmt.Printf("原始 JSON 一条约 %d 字节（title+body+6 个字段，中文按 UTF-8 3 字节算）\n", rawDocBytes(docs[0]))
	fmt.Printf("写入 %d 条耗时 %v（%.0f 条/秒，1000 条一批，refresh 1s）\n", num, d.Round(time.Millisecond),
		float64(num)/d.Seconds())
	fmt.Printf("合并前：%s，段 %d 个，每文档主存储 %.0f 字节\n", catLine("shop_v1"), rawSegs,
		rawPrim/float64(num))
	must("POST", "/shop_v1/_forcemerge?max_num_segments=1", "")
	time.Sleep(2 * time.Second)
	must("POST", "/shop_v1/_flush", "")
	mergedPrim, _ := waitStore("shop_v1")
	mergedSegs := len(segmentRows("shop_v1"))
	fmt.Printf("强制合并成 1 段后：段 %d 个，每文档主存储 %.0f 字节（%.2f KB）\n", mergedSegs,
		mergedPrim/float64(num), mergedPrim/float64(num)/1024)
	fmt.Printf("结论：落盘大小由「映射 + 压缩 + 段合并程度」决定，和原始 JSON 不是一回事；\n")
	fmt.Printf("      原理层算容量时用合并后的 %.0f 字节，不用拍脑袋的 1KB，也不要用原始 JSON 的 %d 字节\n",
		mergedPrim/float64(num), rawDocBytes(docs[0]))

	// ---------- 3 ----------
	hr("3. 想从 3 分片改成 6 分片：改不动")
	code, out := req("PUT", "/shop_v1/_settings", `{"index":{"number_of_shards":6}}`)
	fmt.Printf("PUT /shop_v1/_settings number_of_shards=6 → HTTP %d\n", code)
	fmt.Printf("  %s\n", oneLine(out))
	// 正确做法：新索引 + _reindex + 别名原子切换
	recreate("shop_v2", 6, 1, "1s")
	t0 := time.Now()
	res := must("POST", "/_reindex?wait_for_completion=true&refresh=true",
		`{"source":{"index":"shop_v1"},"dest":{"index":"shop_v2"}}`)
	var rr struct {
		Took     int `json:"took"`
		Created  int `json:"created"`
		Failures []struct {
			Cause struct {
				Reason string `json:"reason"`
			} `json:"cause"`
		} `json:"failures"`
	}
	json.Unmarshal([]byte(res), &rr)
	fmt.Printf("_reindex shop_v1 → shop_v2（6 分片）：created=%d took=%dms 墙钟=%v\n",
		rr.Created, rr.Took, time.Since(t0).Round(time.Millisecond))
	must("POST", "/_aliases", `{"actions":[
		{"add":{"index":"shop_v2","alias":"shop"}},
		{"remove":{"index":"shop_v1","alias":"shop"}}]}`)
	fmt.Println("别名 shop → shop_v2；应用只认别名，切换是原子的（一次请求，不是两条命令）")
	for _, r := range cat("/_cat/aliases/shop?format=json&h=alias,index") {
		fmt.Printf("  alias=%s → index=%s\n", field(r, "alias"), field(r, "index"))
	}
	fmt.Printf("走别名查一次：GET /shop/_count → %d 条\n", countOf("shop"))
	waitGreen("shop_v2")
	fmt.Println("shop_v2 的落点（6 主 6 副，两个节点各 6 份）：")
	for _, r := range cat("/_cat/shards/shop_v2?format=json&h=shard,prirep,state,node&s=shard") {
		fmt.Printf("  shard=%s prirep=%s state=%s node=%s\n", field(r, "shard"),
			field(r, "prirep"), field(r, "state"), field(r, "node"))
	}

	// ---------- 4 ----------
	hr("4. refresh 1s vs 30s：可见性、段数量、合并次数、写入耗时")
	mergeDocs := genDocs(50000)
	type refRes struct {
		iv        string
		elapsed   time.Duration
		segsNow   int
		segsAfter int
		merges    int
		mergeMs   int64
		store     float64
	}
	results := []refRes{}
	for _, iv := range []string{"1s", "30s"} {
		index := "ref_" + strings.TrimSuffix(iv, "s") + "s"
		recreate(index, 3, 1, iv)
		waitGreen(index)
		m0, ms0 := mergeStats()
		// 60 批 × 1000 条、批间隔 300ms：写 5 万条，持续约 20 秒，够 1s 那个索引刷新二十来次
		el := pacedWrite(index, mergeDocs, 1000, 300*time.Millisecond)
		must("POST", "/"+index+"/_refresh", "")
		segsNow := len(segmentRows(index)) // 刚写完：自动合并在后台还没跑
		time.Sleep(8 * time.Second)        // 给后台合并线程时间去合
		must("POST", "/"+index+"/_refresh", "")
		segsAfter := len(segmentRows(index))
		m1, ms1 := mergeStats()
		pri, _ := waitStore(index)
		fmt.Printf("  %s：写入 %v，段 %d → %d（合并后），合并 %d 次 / %dms，主存储 %s\n",
			iv, el.Round(time.Millisecond), segsNow, segsAfter, m1-m0, ms1-ms0, human(pri))
		results = append(results, refRes{iv, el, segsNow, segsAfter, m1 - m0, ms1 - ms0, pri})
	}
	fmt.Printf("%-8s %-12s %-10s %-12s %-10s %-10s %s\n", "refresh", "写入耗时", "段(写完)", "段(8s后)",
		"合并次数", "合并耗时", "主存储")
	for _, r := range results {
		fmt.Printf("%-8s %-12s %-10d %-12s %-10d %-10s %s\n", r.iv,
			r.elapsed.Round(time.Millisecond), r.segsNow, strconv.Itoa(r.segsAfter),
			r.merges, fmt.Sprintf("%dms", r.mergeMs), human(r.store))
	}
	fmt.Printf("（写入节奏相同：60 批 × 1000 条，批间隔 300ms，每个索引写 %d 条）\n", len(mergeDocs))
	fmt.Println("段数按「阶段」读：写完那一刻是「refresh 已经产生、自动合并还没跑」的状态；8 秒后是合并跑过的状态")
	fmt.Println("→ 段数不是凭空涨的：一天的新段数 ≈ (86400 / refresh_interval) × 主分片数，再被合并压下来")

	// 可见性：refresh=-1 时写进去搜不到，refresh=true 才立刻可见
	recreate("vis", 1, 0, "-1")
	req("PUT", "/vis/_doc/1", `{"title":"刚写进来的","category":"cat1"}`)
	fmt.Printf("refresh_interval=-1 时：写完立刻 GET /vis/_count → %d 条\n", countOf("vis"))
	req("PUT", "/vis/_doc/2?refresh=true", `{"title":"带 refresh=true 写","category":"cat1"}`)
	fmt.Printf("带 ?refresh=true 再写一条：GET /vis/_count → %d 条\n", countOf("vis"))
	must("POST", "/vis/_refresh", "")
	fmt.Printf("手动 POST /vis/_refresh 之后：→ %d 条\n", countOf("vis"))

	// ---------- 5 ----------
	hr("5. 副本 0 vs 1：写入没变快，存储翻了一倍")
	repDocs := genDocs(12000)
	for _, r := range []int{0, 1} {
		index := fmt.Sprintf("rep%d", r)
		recreate(index, 3, r, "30s")
		el := bulk(index, repDocs, 500)
		must("POST", "/"+index+"/_refresh", "")
		must("POST", "/"+index+"/_flush", "")
		pri, total := waitStore(index)
		fmt.Printf("replicas=%d：写入 12000 条 %v（%.0f 条/秒） 主存储 %s / 含副本 %s（%.2f 倍）\n",
			r, el.Round(time.Millisecond), float64(len(repDocs))/el.Seconds(),
			human(pri), human(total), total/pri)
	}

	// ---------- 6 ----------
	hr("6. 扇出：同样 40000 条，1 分片 vs 12 分片")
	fanDocs := genDocs(40000)
	for _, sh := range []int{1, 12} {
		index := fmt.Sprintf("fan%d", sh)
		recreate(index, sh, 0, "30s")
		el := bulk(index, fanDocs, 1000)
		must("POST", "/"+index+"/_refresh", "")
		must("POST", "/"+index+"/_forcemerge?max_num_segments=1", "")
		fmt.Printf("%s：%d 分片，写入 %v\n", index, sh, el.Round(time.Millisecond))
	}
	qTerm := `{"size":10,"query":{"term":{"category":"cat3"}}}`
	qAgg := `{"size":0,"query":{"term":{"category":"cat3"}},"aggs":{"cats":{"terms":{"field":"category","size":8}}}}`
	fmt.Printf("%-8s %-24s %-24s %-24s %-24s\n", "索引",
		"第1轮 term p50/p90/墙钟", "第1轮 聚合 p50/p90/墙钟", "第2轮 term", "第2轮 聚合")
	for _, sh := range []int{1, 12} {
		index := fmt.Sprintf("fan%d", sh)
		for i := 0; i < 5; i++ { // 预热，让页缓存热起来
			req("POST", "/"+index+"/_search?request_cache=false", qTerm)
			req("POST", "/"+index+"/_search?request_cache=false", qAgg)
		}
		a1, ax1, aw1 := avgTook(index, qTerm, 30)
		a2, ax2, aw2 := avgTook(index, qAgg, 30)
		b1, bx1, bw1 := avgTook(index, qTerm, 30)
		b2, bx2, bw2 := avgTook(index, qAgg, 30)
		fmt.Printf("%-8s %-24s %-24s %-24s %-24s\n", index,
			fmt.Sprintf("%.0f/%.0f/%.1f", a1, ax1, aw1), fmt.Sprintf("%.0f/%.0f/%.1f", a2, ax2, aw2),
			fmt.Sprintf("%.0f/%.0f/%.1f", b1, bx1, bw1), fmt.Sprintf("%.0f/%.0f/%.1f", b2, bx2, bw2))
	}
	fmt.Println("（每条查询预热 5 次后跑 30 次取 p50/p90；连测两轮看稳定性；request_cache=false 关掉分片请求缓存，否则第 2 次起全是 0ms）")

	// ---------- 7 ----------
	hr("7. 三条真实失败路径")
	code, out = req("POST", "/fan1/_search", `{"from":10000,"size":10,"query":{"match_all":{}}}`)
	fmt.Printf("失败 1 深分页 from=10000 → HTTP %d\n  %s\n", code, oneLine(out))

	// 3 个数据节点，一个分片最多放 3 份（1 主 + 2 副）。replicas=3 就是 4 份，必有 1 份无处落
	recreate("noalloc", 3, 3, "1s")
	time.Sleep(3 * time.Second)
	st2, _, _ := health()
	pri, rep, un := shardState("noalloc")
	fmt.Printf("失败 2 replicas=3 但只有 3 个数据节点（每分片最多 3 份）→ health=%s 主 %d / 副本 %d / 未分配 %d\n",
		st2, pri, rep, un)
	for _, r := range cat("/_cat/shards/noalloc?format=json&h=shard,prirep,state,node&s=shard") {
		if field(r, "state") != "STARTED" {
			fmt.Printf("  shard=%s prirep=%s state=%s node=%s\n", field(r, "shard"),
				field(r, "prirep"), field(r, "state"), field(r, "node"))
		}
	}
	must("PUT", "/noalloc/_settings", `{"index":{"number_of_replicas":1}}`)
	waitGreen("noalloc")
	st3, _, _ := health()
	fmt.Printf("改回 replicas=1 → health=%s\n", st3)

	// ---------- 8 ----------
	hr("8. 可退：refresh 在线改、别名回滚")
	code, out = req("PUT", "/ref_1s/_settings", `{"index":{"refresh_interval":"30s"}}`)
	fmt.Printf("PUT /ref_1s/_settings refresh_interval=30s → HTTP %d（dynamic，不用重建索引）\n", code)
	fmt.Printf("  读回：%s\n", settingOf("ref_1s", "refresh_interval"))
	fmt.Println("refresh_interval 是 dynamic（在线可改）；number_of_shards 是 static（只能 400 + reindex）")
	must("POST", "/_aliases", `{"actions":[
		{"add":{"index":"shop_v1","alias":"shop"}},
		{"remove":{"index":"shop_v2","alias":"shop"}}]}`)
	for _, r := range cat("/_cat/aliases/shop?format=json&h=alias,index") {
		fmt.Printf("回滚后：alias=%s → index=%s（%d 条）\n", field(r, "alias"),
			field(r, "index"), countOf(field(r, "index")))
	}
}

func oneLine(s string) string {
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		if e, ok := v["error"]; ok {
			if m, ok := e.(map[string]interface{}); ok {
				// 深分页这类错误外层是 "all shards failed"，真正的原因在 root_cause[0]
				if rc, ok := m["root_cause"].([]interface{}); ok && len(rc) > 0 {
					if first, ok := rc[0].(map[string]interface{}); ok {
						return fmt.Sprint(first["type"]) + ": " + fmt.Sprint(first["reason"])
					}
				}
				r, _ := m["reason"].(string)
				t, _ := m["type"].(string)
				return t + ": " + r
			}
			return fmt.Sprint(e)
		}
	}
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 400 {
		s = s[:400] + "…"
	}
	return s
}

