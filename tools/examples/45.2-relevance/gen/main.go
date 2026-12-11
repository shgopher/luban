package main

// 一次性工具：把候选语料喂给本机 ES 的 smartcn，导出真实切分结果，
// 生成 code/corpus.json 的 title_terms / body_terms。
// 用法：ES_URL=http://127.0.0.1:9220 go run ./gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

type rawDoc struct {
	ID           int    `json:"id"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Sales        int    `json:"sales"`
	PublishDate  string `json:"publish_date"`
	Relevance    int    `json:"relevance"`
}

var docs = []rawDoc{
	{0, "手机屏幕更换教程", "手把手教你换手机屏幕，拆机、加热、分离、贴合四个步骤，附工具清单", 120, "2026-11-20", 3},
	{1, "手机维修 屏幕维修 电池维修 主板维修 摄像头维修", "本店提供手机维修、屏幕维修、电池维修、主板维修、摄像头维修，上门快修", 15, "2026-12-01", 0},
	{2, "手机屏幕保护膜", "钢化膜，适配主流机型，防指纹", 9800, "2026-12-05", 2},
	{3, "手机", "手机", 5, "2026-01-01", 0},
	{4, "笔记本电脑屏幕维修指南", "包含拆机步骤与注意事项，笔记本屏幕更换流程", 60, "2026-10-01", 0},
	{5, "手机屏幕总成 原装拆机件", "屏幕总成，含排线与支架，适配多款机型", 340, "2026-11-02", 3},
	{6, "手机壳 手机膜 手机支架 套装", "三件套：硅胶壳、钢化膜、桌面支架", 2100, "2026-12-08", 0},
	{7, "换屏幕要多少钱", "手机换屏幕价格参考，官方售后与第三方维修对比", 88, "2026-09-15", 2},
	{8, "屏幕清洁剂 手机适用", "清洁剂喷雾，适用手机屏幕与笔记本屏幕", 430, "2026-11-11", 1},
	{9, "手机屏幕碎了怎么办", "先判断是外屏还是内屏，再决定维修还是换机", 260, "2026-12-03", 3},
	{10, "曲面屏手机贴膜教程", "曲面屏贴膜需要软膜与定位器", 150, "2026-08-20", 1},
	{11, "手机维修报价单", "屏幕 电池 主板 摄像头 听筒 尾插 各类维修报价", 30, "2026-07-01", 1},
	// 刚上架、销量为 0 的商品：log(0) 会把它算成 -Infinity
	{12, "手机屏幕上门维修", "同城上门换手机屏幕，含人工与配件", 0, "2026-12-10", 3},
}

type analyzeResp struct {
	Tokens []struct {
		Token string `json:"token"`
	} `json:"tokens"`
}

func analyze(base, field, text string) []string {
	req, _ := json.Marshal(map[string]string{"field": field, "text": text})
	resp, err := http.Post(base+"/gen_tmp_452/_analyze", "application/json", bytes.NewReader(req))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	var out analyzeResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		panic(err)
	}
	terms := make([]string, 0, len(out.Tokens))
	for _, t := range out.Tokens {
		terms = append(terms, t.Token)
	}
	return terms
}

func main() {
	base := os.Getenv("ES_URL")
	if base == "" {
		base = "http://127.0.0.1:9220"
	}
	// 先建一个临时索引，只为拿到 field 级别的分析器切分
	mk := `{"settings":{"number_of_shards":1,"number_of_replicas":0},"mappings":{"properties":{"title":{"type":"text","analyzer":"smartcn"},"body":{"type":"text","analyzer":"smartcn"}}}}`
	req, _ := http.NewRequest("PUT", base+"/gen_tmp_452", bytes.NewReader([]byte(mk)))
	req.Header.Set("Content-Type", "application/json")
	http.DefaultClient.Do(req)

	type outDoc struct {
		ID          int      `json:"id"`
		Title       string   `json:"title"`
		Body        string   `json:"body"`
		TitleTerms  []string `json:"title_terms"`
		BodyTerms   []string `json:"body_terms"`
		Sales       int      `json:"sales"`
		PublishDate string   `json:"publish_date"`
		Relevance   int      `json:"relevance"`
	}
	out := make([]outDoc, 0, len(docs))
	for _, d := range docs {
		tt := analyze(base, "title", d.Title)
		bt := analyze(base, "body", d.Body)
		fmt.Printf("doc%d title %v\n     body  %v\n", d.ID, tt, bt)
		out = append(out, outDoc{d.ID, d.Title, d.Body, tt, bt, d.Sales, d.PublishDate, d.Relevance})
	}
	buf, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile("../code/corpus.json", buf, 0644); err != nil {
		panic(err)
	}
	del, _ := http.NewRequest("DELETE", base+"/gen_tmp_452", nil)
	http.DefaultClient.Do(del)
	fmt.Println("\n已写入 ../code/corpus.json")
}
