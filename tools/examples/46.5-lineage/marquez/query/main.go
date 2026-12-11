// 查 Marquez 里的血缘：表级单向影响面、列级追源、列级影响面。
//
// 三个模式对应三个真实问题：
//
//	-mode=table  -node=ods.ods_orders          改这张表，下游哪些任务和看板要动
//	-mode=trace  -node=ads.ads_report.gmv      这个指标来自哪一列
//	-mode=cols   -node=ods.ods_orders.refund_amount  改这一列，哪些列会跟着变
//
// 为什么要自己写这层遍历：Marquez 的 /api/v1/lineage 返回的是**连通子图**，
// 上游下游都在里面；/api/v1/column-lineage 默认只给**上游**。单向影响面
// 得由调用方按边方向走一遍，这就是原理版那段 BFS 在做的事。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
)

const base = "http://127.0.0.1:15000/api/v1"

type edge struct {
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
}

type graphNode struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	InEdges  []edge `json:"inEdges"`
	OutEdges []edge `json:"outEdges"`
	Data     struct {
		Name  string `json:"name"`
		State string `json:"state"`
	} `json:"data"`
}

type graphResp struct {
	Graph []graphNode `json:"graph"`
}

type columnLineage struct {
	Name        string `json:"name"`
	InputFields []struct {
		Dataset string `json:"dataset"`
		Field   string `json:"field"`
	} `json:"inputFields"`
}

type datasetDetail struct {
	Name          string          `json:"name"`
	ColumnLineage []columnLineage `json:"columnLineage"`
}

func get(path string, v any) error {
	resp, err := http.Get(base + path) // 本机直连，不走代理
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, v)
}

func enc(s string) string { // namespace 里有 ://，整体编码一次
	return strings.NewReplacer(":", "%3A", "/", "%2F").Replace(url.PathEscape(s))
}

// 表级：从 dataset:<ns>:<name> 出发，按 outEdges 方向走，只把 dataset 节点计入跳数。
func tableImpact(ns, name string) {
	var g graphResp
	if err := get("/lineage?nodeId="+url.QueryEscape("dataset:"+ns+":"+name)+"&depth=10", &g); err != nil {
		fmt.Fprintln(os.Stderr, "查表级血缘失败:", err)
		os.Exit(1)
	}
	adj := map[string][]string{}
	typ := map[string]string{}
	for _, n := range g.Graph {
		typ[n.ID] = n.Type
		for _, e := range n.OutEdges {
			adj[e.Origin] = append(adj[e.Origin], e.Destination)
		}
	}
	start := "dataset:" + ns + ":" + name
	level := map[string]int{start: 0}
	type step struct {
		id string
		d  int
	}
	queue := []step{{start, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range adj[cur.id] {
			if _, ok := level[nxt]; ok {
				continue
			}
			if typ[nxt] == "DATASET" { // 每次落地到数据集算一跳，中间的 job 不计数
				level[nxt] = cur.d + 1
			} else {
				level[nxt] = cur.d
			}
			queue = append(queue, step{nxt, level[nxt]})
		}
	}
	byLevel := map[int][]string{}
	for id, lv := range level {
		if lv > 0 && typ[id] == "DATASET" { // job 节点只是过路的中间站，不进清单
			byLevel[lv] = append(byLevel[lv], strings.TrimPrefix(id, "dataset:"+ns+":"))
		}
	}
	var ls []int
	for lv := range byLevel {
		ls = append(ls, lv)
	}
	sort.Ints(ls)
	total := 0
	for _, lv := range ls {
		nodes := byLevel[lv]
		sort.Strings(nodes)
		total += len(nodes)
		fmt.Printf("%d 跳：%v\n", lv, nodes)
	}
	fmt.Printf("合计 %d 个下游数据集（%s）\n", total, name)
}

// 列级：Marquez 的 column-lineage 只沿上游走，返回的边是 origin=self -> destination=上游。
func columnTrace(ns, table, field string) {
	var g graphResp
	nodeID := url.QueryEscape("datasetField:" + ns + ":" + table + ":" + field)
	if err := get("/column-lineage?nodeId="+nodeID+"&lineageDepth=10", &g); err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			fmt.Printf("⚠ %s.%s 在血缘库里没有列记录：这条链只剩表级边（SELECT * / 没登记列）\n", table, field)
			return
		}
		fmt.Fprintln(os.Stderr, "查列级血缘失败:", err)
		os.Exit(1)
	}
	if len(g.Graph) == 0 {
		fmt.Printf("⚠ %s.%s 没有上游列（要么它是 ODS 源头，要么这条链断在第一跳）\n", table, field)
		return
	}
	up := map[string][]string{}
	for _, n := range g.Graph {
		for _, e := range n.InEdges {
			up[e.Origin] = append(up[e.Origin], e.Destination)
		}
	}
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		for _, u := range up[id] {
			fmt.Printf("%s%s ← %s\n", strings.Repeat("  ", depth), short(id, ns), short(u, ns))
			walk(u, depth+1)
		}
	}
	walk("datasetField:"+ns+":"+table+":"+field, 0)
}

func short(id, ns string) string {
	return strings.TrimPrefix(id, "datasetField:"+ns+":")
}

// 列级影响面：官方接口不给下游，只好把每个数据集的 columnLineage 拉回来建反向索引。
func columnImpact(ns, table, field string) {
	var list struct {
		TotalCount int             `json:"totalCount"`
		Datasets   []datasetDetail `json:"datasets"`
	}
	if err := get("/namespaces/"+enc(ns)+"/datasets", &list); err != nil {
		fmt.Fprintln(os.Stderr, "列数据集失败:", err)
		os.Exit(1)
	}
	down := map[string][]string{}
	edges := 0
	for _, d := range list.Datasets {
		var detail datasetDetail
		if err := get("/namespaces/"+enc(ns)+"/datasets/"+url.PathEscape(d.Name), &detail); err != nil {
			fmt.Fprintln(os.Stderr, "读数据集失败:", err)
			os.Exit(1)
		}
		for _, c := range detail.ColumnLineage {
			for _, in := range c.InputFields {
				src := in.Dataset + "." + in.Field
				dst := detail.Name + "." + c.Name
				down[src] = append(down[src], dst)
				edges++
			}
		}
	}
	fmt.Printf("（读了 %d 个数据集 / %d 条列级边）\n", list.TotalCount, edges)

	start := table + "." + field
	hit := []string{}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range down[cur] {
			if !seen[nxt] {
				seen[nxt] = true
				hit = append(hit, nxt)
				queue = append(queue, nxt)
			}
		}
	}
	sort.Strings(hit)
	fmt.Printf("改 %s 会波及 %d 列：\n", start, len(hit))
	for _, h := range hit {
		fmt.Printf("  - %s\n", h)
	}
}

func main() {
	mode := flag.String("mode", "table", "table / trace / cols")
	node := flag.String("node", "ods.ods_orders", "table 模式给表名，trace/cols 模式给 表.列")
	ns := flag.String("ns", "hive://prod", "命名空间")
	flag.Parse()

	switch *mode {
	case "table":
		tableImpact(*ns, *node)
	case "trace", "cols":
		i := strings.LastIndex(*node, ".")
		if i < 0 {
			fmt.Fprintln(os.Stderr, "trace/cols 模式要 表.列，例如 ads.ads_report.gmv")
			os.Exit(1)
		}
		if *mode == "trace" {
			columnTrace(*ns, (*node)[:i], (*node)[i+1:])
		} else {
			columnImpact(*ns, (*node)[:i], (*node)[i+1:])
		}
	}
}
