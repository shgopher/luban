// 把 parse/edges.json 里的血缘边，用 OpenLineage 事件发给 Marquez。
//
// 一条事件 = 一次任务运行：job 名 + 输入表 + 输出表 + 输出表的两个 facet
// （schema 说这张表有哪些列，columnLineage 说每个列由哪些上游列算出来）。
// Marquez 收到后建节点、建边，之后就能按 nodeId 查上下游。
//
// 用法：
//
//	go run . -file ../parse/edges.json                       # 正常发 START + COMPLETE
//	go run . -file ../parse/edges.json -ns hive://staging     # 换命名空间（演示图被切成两半）
//	go run . -file ../parse/edges.json -start-only ads.ads_report  # 只发 START（演示 run 永远 RUNNING）
package main

import (
	"bytes"
	"crypto/md5"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"time"
)

type job struct {
	SQL     string `json:"sql"`
	Job     string `json:"job"`
	Inputs  []string
	Outputs []string
	Columns []struct {
		Out       string                          `json:"out"`
		Inputs    []struct{ Table, Field string } `json:"inputs"`
		Transform string                          `json:"transform"`
	} `json:"columns"`
}

type edgesDoc struct {
	Dialect string `json:"dialect"`
	Jobs    []job  `json:"jobs"`
}

// 固定的 runId：重跑不会在 Marquez 里堆出一串孤儿 run。
func runID(name string) string {
	sum := md5.Sum([]byte(name))
	b := sum[:16]
	b[6] = b[6]&0x0f | 0x30 // UUID v3 的版本位
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 变体位
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func dataset(ns, name string, facets map[string]any) map[string]any {
	d := map[string]any{"namespace": ns, "name": name}
	if facets != nil {
		d["facets"] = facets
	}
	return d
}

func schemaFacet(fields []string) map[string]any {
	sort.Strings(fields)
	fs := make([]map[string]any, 0, len(fields))
	for _, f := range fields {
		fs = append(fs, map[string]any{"name": f, "type": "decimal(18,2)"})
	}
	return map[string]any{
		"_producer":  "luban-46.5-example",
		"_schemaURL": "https://openlineage.io/spec/facets/1-0-0/SchemaDatasetFacet.json",
		"fields":     fs,
	}
}

func main() {
	file := flag.String("file", "../parse/edges.json", "parse/lineage_sqlglot.py 产出的边文件")
	ns := flag.String("ns", "hive://prod", "数据集与任务的命名空间")
	endpoint := flag.String("url", "http://127.0.0.1:15000/api/v1/lineage", "Marquez 的 lineage 接口")
	startOnly := flag.String("start-only", "", "只对这个 job 发 START 不发 COMPLETE")
	only := flag.String("only", "", "只发这个 job，其余跳过")
	dry := flag.Bool("dry", false, "只打印事件，不发请求")
	flag.Parse()

	raw, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读不到边文件:", err)
		os.Exit(1)
	}
	var doc edgesDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Fprintln(os.Stderr, "边文件格式不对:", err)
		os.Exit(1)
	}

	sent, cols := 0, 0
	for _, j := range doc.Jobs {
		if *only != "" && j.Job != *only {
			continue
		}
		inFields := map[string][]string{}
		lineageFields := map[string]any{}
		for _, c := range j.Columns {
			colName := c.Out[len(j.Job)+1:] // "dws.dws_sales.gmv" -> "gmv"
			in := []map[string]any{}
			for _, i := range c.Inputs {
				in = append(in, map[string]any{"namespace": *ns, "name": i.Table, "field": i.Field})
				inFields[i.Table] = append(inFields[i.Table], i.Field)
			}
			lineageFields[colName] = map[string]any{
				"inputFields":               in,
				"transformationType":        "DIRECT",
				"transformationDescription": c.Transform,
			}
			cols++
		}

		outFields := make([]string, 0, len(j.Columns))
		for _, c := range j.Columns {
			outFields = append(outFields, c.Out[len(j.Job)+1:])
		}

		inputs := []map[string]any{}
		for _, t := range j.Inputs {
			inputs = append(inputs, dataset(*ns, t, map[string]any{"schema": schemaFacet(inFields[t])}))
		}
		outFacets := map[string]any{"schema": schemaFacet(outFields)}
		if len(lineageFields) > 0 { // 没有列级边（例如 SELECT *）就只发表级边
			outFacets["columnLineage"] = map[string]any{
				"_producer":  "luban-46.5-example",
				"_schemaURL": "https://openlineage.io/spec/facets/1-0-0/ColumnLineageDatasetFacet.json",
				"fields":     lineageFields,
			}
		}
		outputs := []map[string]any{dataset(*ns, j.Outputs[0], outFacets)}

		events := []string{"START", "COMPLETE"}
		if *startOnly == j.Job {
			events = []string{"START"}
		}
		for _, et := range events {
			body := map[string]any{
				"eventType": et,
				"eventTime": time.Now().UTC().Format(time.RFC3339Nano),
				"producer":  "luban-46.5-example",
				"run":       map[string]any{"runId": runID(j.Job)},
				"job":       map[string]any{"namespace": *ns, "name": j.Job},
				"inputs":    inputs,
				"outputs":   outputs,
			}
			buf, _ := json.Marshal(body)
			if *dry {
				fmt.Printf("%s %s %d bytes\n", et, j.Job, len(buf))
				continue
			}
			code, err := post(*endpoint, buf)
			if err != nil || code >= 300 {
				fmt.Printf("✗ %s %s -> HTTP %d %v\n", et, j.Job, code, err)
				os.Exit(1)
			}
		}
		sent++
		note := ""
		if len(j.Columns) == 0 {
			note = "  （只有表级边：SELECT * 拆不出列）"
		}
		fmt.Printf("✓ %-18s 输入 %d 表 / 输出 %d 列 / 列级边 %d%s\n", j.Job, len(j.Inputs), len(outFields), len(j.Columns), note)
	}
	fmt.Printf("\n%d 个任务 / %d 条列级边 / 命名空间 %s\n", sent, cols, *ns)
}

func post(url string, body []byte) (int, error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
