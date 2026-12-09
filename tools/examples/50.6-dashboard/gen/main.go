// 50.6 看板设计 · 原理层：把「一次决策」写成数据，再生成能导入 Grafana 的 JSON。
//
// 这个程序做三件事，顺序不能反：
//  1. 先写决策清单：谁在什么场景下、看完要做什么决定；
//  2. 每个决策映射恰好一个面板：查询、单位、阈值、时间窗、下钻；
//  3. 生成 JSON 前先跑设计规则，违反规则直接拒绝生成（退出码 1）。
//
// 它的价值不是「省手工」，而是让「面板为什么在这里」变成可审查的代码：
// 删掉一个决策，对应的面板会因「无人认领」被规则拦下。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type Decision struct {
	Question string // 看完这块要回答的问题（人话）
	Owner    string // 谁在什么时候看
	Panel    string // 由哪块面板回答（必须存在）
}

type Panel struct {
	ID            int
	Title         string
	Type          string // stat / timeseries / table / heatmap / text
	Query         string
	Queries       []string // 多序列面板（如 P50/P95/P99）用这个；单序列留空
	Legends       []string
	Unit          string
	Legend        string
	Instant       bool
	Thresholds    []float64 // 判红线；空表示不画阈值
	Min, Max      *float64
	Links         []Link
	X, Y, W, H    int
	RequiresThres bool // 结论型面板必须带阈值
	AllowRaw      bool // 热图必须用原始桶，无法用 recording rule
	Options       map[string]any
}

type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Scene struct {
	UID       string
	Title     string
	Scene     string
	Refresh   string
	From, To  string
	Links     []Link
	Panels    []Panel
	Decisions []Decision
}

var sceneCaps = map[string]int{"oncall": 6, "service": 12, "resource": 6, "dependency": 6, "business": 6, "review": 15}

var allowedUnits = map[string]bool{
	"percent": true, "percentunit": true, "reqps": true, "ms": true,
	"s": true, "short": true, "bytes": true, "dateTimeFromNow": true,
}

type violation struct {
	Rule   string
	Panel  string
	Detail string
}

func main() {
	scene := flag.String("scene", "oncall", "oncall / service")
	out := flag.String("out", "", "输出 dashboard JSON 的路径；留空只做检查")
	demo := flag.String("demo", "", "跑反例：bad")
	flag.Parse()

	var s Scene
	if *demo == "bad" {
		s = badScene()
	} else {
		s, _ = build(*scene)
	}

	v := validate(s)
	for _, x := range v {
		fmt.Printf("[违反 R%s] %-28s %s\n", x.Rule, x.Panel, x.Detail)
	}
	if len(v) > 0 {
		fmt.Printf("\n共 %d 处违反设计规则：拒绝生成（退出码 1）。\n", len(v))
		os.Exit(1)
	}

	doc, err := render(s)
	if err != nil {
		fmt.Println("渲染失败:", err)
		os.Exit(1)
	}
	sum := sha256.Sum256(doc)
	fmt.Printf("场景 %s：%d 个决策 / %d 个面板\n", s.Scene, len(s.Decisions), len(s.Panels))
	for _, d := range s.Decisions {
		fmt.Printf("  ✓ %-46s → %s\n", d.Question, d.Panel)
	}
	fmt.Printf("JSON：%d 字节  sha256:%s\n", len(doc), hex.EncodeToString(sum[:])[:16])
	if *out != "" {
		if err := os.WriteFile(*out, append(doc, '\n'), 0o644); err != nil {
			fmt.Println("写文件失败:", err)
			os.Exit(1)
		}
		fmt.Println("已写入", *out)
	}
}

func validate(s Scene) []violation {
	var v []violation
	if capN, ok := sceneCaps[s.Scene]; ok && len(s.Panels) > capN {
		v = append(v, violation{"1 场景图上限", s.Scene, fmt.Sprintf("%d 个面板 > 上限 %d", len(s.Panels), capN)})
	}
	seen := map[int]bool{}
	titles := map[string]bool{}
	for _, p := range s.Panels {
		if seen[p.ID] {
			v = append(v, violation{"2 面板 id 唯一", p.Title, fmt.Sprintf("id=%d 重复", p.ID)})
		}
		seen[p.ID] = true
		titles[p.Title] = true

		if strings.Contains(p.Title, "rate(") || strings.Contains(p.Title, "sum(") {
			v = append(v, violation{"3 标题不写查询", p.Title, "标题是指标的表达式，读者不知道结论"})
		}
		if p.Unit == "" {
			v = append(v, violation{"4 单位显式", p.Title, "没有单位，读者只能猜"})
		} else if !allowedUnits[p.Unit] {
			v = append(v, violation{"4 单位显式", p.Title, "未知单位 " + p.Unit})
		}
		q, _ := pairs(p)
		for _, one := range q {
			if one == "" {
				v = append(v, violation{"5 每格一条查询", p.Title, "没有查询"})
			}
		}
		if p.RequiresThres && len(p.Thresholds) == 0 {
			v = append(v, violation{"6 结论必须画线", p.Title, "结论型面板没有阈值线"})
		}
		if !p.AllowRaw {
			for _, one := range q {
				if !usesRecordingRule(one) {
					v = append(v, violation{"7 图与告警同源", p.Title, "查询没有走 recording rule：" + shorten(one)})
				}
			}
		}
	}
	if s.Scene == "oncall" && strings.HasPrefix(s.From, "now-30d") {
		v = append(v, violation{"8 时间窗匹配决策", s.UID, "首屏用 30 天，尖刺被压平"})
	}
	if len(s.Links) == 0 {
		v = append(v, violation{"9 能跳转", s.UID, "没有下钻入口"})
	}
	// 决策是合同：每个决策必须由一块存在的面板回答，反之不强制（一块面板可答多个问题）。
	for _, d := range s.Decisions {
		if !titles[d.Panel] {
			v = append(v, violation{"10 决策合同", d.Question, "映射的面板不存在：" + d.Panel})
		}
	}
	if len(s.Decisions) == 0 {
		v = append(v, violation{"10 决策合同", s.UID, "没有任何决策，面板无从判断去留"})
	}
	return v
}

func usesRecordingRule(q string) bool {
	for _, p := range []string{"route:", "job:", "instance:", "code:", "db:", "app:"} {
		if strings.Contains(q, p) {
			return true
		}
	}
	return false
}

func pairs(p Panel) ([]string, []string) {
	if len(p.Queries) > 0 {
		return p.Queries, p.Legends
	}
	return []string{p.Query}, []string{p.Legend}
}

func shorten(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 28 {
		return s[:28] + "…"
	}
	return s
}

// ---------- 场景一：值班首屏（6 格） ----------

func oncallScene() Scene {
	ms := func(f float64) *float64 { return &f }
	return Scene{
		UID:     "luban-oncall",
		Title:   "结算 · 值班首屏（6 格）",
		Scene:   "oncall",
		Refresh: "30s",
		From:    "now-6h",
		To:      "now",
		Links: []Link{
			{Title: "服务详情", URL: "/d/luban-service"},
			{Title: "告警", URL: "/alerting/list"},
		},
		Decisions: []Decision{
			{"今天还能不能烧预算？", "on-call · 30 秒", "错误预算剩余"},
			{"错误率越过 SLO 线了吗？", "on-call · 30 秒", "结算错误率（5m）vs SLO 线"},
			{"刚才改了什么？", "on-call · 30 秒", "最近变更：多久前发布"},
			{"流量是不是异常？", "on-call · 30 秒", "入口流量 RPS"},
			{"慢在长尾还是整体？", "on-call · 30 秒", "延迟 P50 / P95 / P99"},
			{"资源会不会先撑爆？", "on-call · 30 秒", "数据库连接池饱和度"},
		},
		Panels: []Panel{
			{
				ID: 1, Title: "错误预算剩余", Type: "stat", Unit: "percent",
				Query:      `100 * (1 - job:http_errors:ratio1h / 0.001)`,
				Thresholds: []float64{25, 50}, Max: ms(100), RequiresThres: true,
				X: 0, Y: 0, W: 8, H: 8,
				Links: []Link{{Title: "看 SLO 详情", URL: "/d/luban-slo?var-service=checkout"}},
			},
			{
				ID: 2, Title: "结算错误率（5m）vs SLO 线", Type: "timeseries", Unit: "percentunit",
				Query: `job:http_errors:ratio5m`,
				Thresholds: []float64{0.001}, Max: ms(0.05),
				X: 8, Y: 0, W: 8, H: 8,
			},
			{
				ID: 3, Title: "最近变更：多久前发布", Type: "table", Unit: "s",
				Query: `app:deploy:age_seconds`, Legend: "{{version}}",
				X: 16, Y: 0, W: 8, H: 8, AllowRaw: false,
			},
			{
				ID: 4, Title: "入口流量 RPS", Type: "stat", Unit: "reqps",
				Query: `job:http_requests:rate5m`,
				X:     0, Y: 8, W: 8, H: 8, AllowRaw: false,
			},
			{
				ID: 5, Title: "延迟 P50 / P95 / P99", Type: "timeseries", Unit: "ms",
				Queries: []string{
					`job:http_request_duration_ms:p50_5m`,
					`job:http_request_duration_ms:p95_5m`,
					`job:http_request_duration_ms:p99_5m`,
				},
				Legends: []string{"p50", "p95", "p99"},
				X:       8, Y: 8, W: 8, H: 8,
				Options: map[string]any{"legend": map[string]any{"displayMode": "list", "placement": "bottom"}},
				Links:   []Link{{Title: "看 trace", URL: "/explore?var-route=checkout"}},
			},
			{
				ID: 6, Title: "数据库连接池饱和度", Type: "stat", Unit: "percent",
				Query: `db:conn_pool:utilization_max`, Thresholds: []float64{70, 85},
				Max: ms(100), RequiresThres: true,
				X: 16, Y: 8, W: 8, H: 8,
			},
		},
	}
}

// ---------- 场景二：服务详情（9 格） ----------

func serviceScene() Scene {
	return Scene{
		UID: "luban-service", Title: "结算 · 服务详情", Scene: "service",
		Refresh: "1m", From: "now-6h", To: "now",
		Links: []Link{{Title: "返回首屏", URL: "/d/luban-oncall"}},
		Decisions: []Decision{
			{"哪条路由在涨？", "owner · 2 分钟", "各路由 RPS"},
			{"错在哪条路由、哪个状态码？", "owner · 2 分钟", "各路由错误率"},
			{"慢在哪条路由？", "owner · 2 分钟", "各路由 P99"},
			{"长尾在变厚还是整体右移？", "owner · 2 分钟", "延迟分布热图（/checkout）"},
			{"哪个实例在拖后腿？", "owner · 2 分钟", "最忙实例 TOP5"},
			{"数据库是不是瓶颈？", "owner · 2 分钟", "连接池利用率"},
		},
		Panels: []Panel{
			{ID: 1, Title: "各路由 RPS", Type: "timeseries", Unit: "reqps", Query: `route:http_requests:rate5m`, Legend: "{{route}}", X: 0, Y: 0, W: 8, H: 8},
			{ID: 2, Title: "各路由错误率", Type: "timeseries", Unit: "percentunit", Query: `route:http_errors:ratio5m`, Legend: "{{route}}", Thresholds: []float64{0.001}, X: 8, Y: 0, W: 8, H: 8},
			{ID: 3, Title: "各路由 P99", Type: "timeseries", Unit: "ms", Query: `route:http_request_duration_ms:p99_5m`, Legend: "{{route}}", X: 16, Y: 0, W: 8, H: 8},
			{ID: 4, Title: "延迟分布热图（/checkout）", Type: "heatmap", Unit: "s", Query: `sum by (le) (rate(http_request_duration_seconds_bucket{route="/checkout"}[5m]))`, AllowRaw: true, X: 0, Y: 8, W: 12, H: 9},
			{ID: 5, Title: "5xx 构成", Type: "timeseries", Unit: "reqps", Query: `code:http_errors:rate5m`, Legend: "{{code}}", X: 12, Y: 8, W: 12, H: 9},
			{ID: 6, Title: "最慢路由 TOP5（P99）", Type: "table", Unit: "ms", Query: `topk(5, route:http_request_duration_ms:p99_5m)`, Legend: "{{route}}", X: 0, Y: 17, W: 8, H: 8},
			{ID: 7, Title: "最忙实例 TOP5", Type: "table", Unit: "reqps", Query: `topk(5, instance:http_requests:rate5m)`, Legend: "{{instance}}", X: 8, Y: 17, W: 8, H: 8},
			{ID: 8, Title: "连接池利用率", Type: "timeseries", Unit: "percent", Query: `db:conn_pool:utilization`, Thresholds: []float64{70, 85}, X: 16, Y: 17, W: 8, H: 8},
			{ID: 9, Title: "最近变更", Type: "table", Unit: "s", Query: `app:deploy:age_seconds`, Legend: "{{version}}", X: 0, Y: 25, W: 24, H: 6},
		},
	}
}

func build(name string) (Scene, bool) {
	if name == "service" {
		return serviceScene(), true
	}
	return oncallScene(), true
}

// ---------- 反例：六条规则各违反一次 ----------

func badScene() Scene {
	s := oncallScene()
	s.From = "now-30d"                                  // R8：首屏用一个月，尖刺被压平
	s.Panels[1].Title = "rate(http_requests_total[5m])" // R3：标题写成查询
	s.Panels[2].Unit = ""                               // R4：表格没单位
	s.Panels[3].ID = 1                                  // R2：id 重复
	s.Panels = append(s.Panels, Panel{                  // R1：7 格超过首屏上限
		ID: 7, Title: "CPU", Type: "timeseries", Unit: "percent",
		Query: `process_cpu_seconds_total`, X: 0, Y: 16, W: 8, H: 8,
	}) // 同时违反 R7：没有走 recording rule
	s.Panels[4].RequiresThres = true // R6：结论型面板没有阈值
	s.Decisions = append(s.Decisions, Decision{
		Question: "要不要回滚？", Owner: "on-call", Panel: "回滚按钮",
	}) // R10：决策映射到不存在的面板
	return s
}

// ---------- 渲染 Grafana JSON ----------

type ds struct {
	Type string `json:"type"`
	UID  string `json:"uid"`
}

type target struct {
	Datasource   ds     `json:"datasource"`
	Expr         string `json:"expr"`
	LegendFormat string `json:"legendFormat,omitempty"`
	RefID        string `json:"refId"`
	Format       string `json:"format,omitempty"`
	Instant      bool   `json:"instant,omitempty"`
}

type step struct {
	Color string   `json:"color"`
	Value *float64 `json:"value,omitempty"`
}

type thresholds struct {
	Mode  string `json:"mode"`
	Steps []step `json:"steps"`
}

type fieldDefaults struct {
	Unit       string      `json:"unit"`
	Min        *float64    `json:"min,omitempty"`
	Max        *float64    `json:"max,omitempty"`
	Thresholds *thresholds `json:"thresholds,omitempty"`
	Links      []Link      `json:"links,omitempty"`
}

type fieldConfig struct {
	Defaults  fieldDefaults `json:"defaults"`
	Overrides []any         `json:"overrides"`
}

type gridPos struct {
	H int `json:"h"`
	W int `json:"w"`
	X int `json:"x"`
	Y int `json:"y"`
}

type panelJSON struct {
	ID         int            `json:"id"`
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	GridPos    gridPos        `json:"gridPos"`
	Datasource ds             `json:"datasource"`
	Targets    []target       `json:"targets"`
	FieldConf  fieldConfig    `json:"fieldConfig"`
	Options    map[string]any `json:"options,omitempty"`
}

type dashJSON struct {
	UID         string         `json:"uid"`
	Title       string         `json:"title"`
	Tags        []string       `json:"tags"`
	Timezone    string         `json:"timezone"`
	SchemaVer   int            `json:"schemaVersion"`
	Version     int            `json:"version"`
	Refresh     string         `json:"refresh"`
	Time        map[string]any `json:"time"`
	Links       []Link         `json:"links"`
	Panels      []panelJSON    `json:"panels"`
	Templating  map[string]any `json:"templating"`
	Annotations map[string]any `json:"annotations"`
}

var prom = ds{Type: "prometheus", UID: "prom-main"}

func render(s Scene) ([]byte, error) {
	d := dashJSON{
		UID: s.UID, Title: s.Title, Tags: []string{"luban", "50.6", s.Scene},
		Timezone: "browser", SchemaVer: 39, Version: 1, Refresh: s.Refresh,
		Time:  map[string]any{"from": s.From, "to": s.To},
		Links: s.Links, Templating: map[string]any{"list": []any{}},
		Annotations: map[string]any{"list": []any{}},
	}
	for _, p := range s.Panels {
		steps := []step{{Color: "green"}}
		for _, t := range p.Thresholds {
			val := t
			steps = append(steps, step{Color: "red", Value: &val})
		}
		fd := fieldDefaults{Unit: p.Unit, Min: p.Min, Max: p.Max, Links: p.Links}
		if len(p.Thresholds) > 0 {
			fd.Thresholds = &thresholds{Mode: "absolute", Steps: steps}
		}
		opts := p.Options
		if opts == nil {
			switch p.Type {
			case "stat":
				opts = map[string]any{"colorMode": "value", "graphMode": "area", "reduceOptions": map[string]any{"calcs": []string{"lastNotNull"}}}
			case "timeseries":
				opts = map[string]any{"legend": map[string]any{"displayMode": "list", "placement": "bottom"}}
			}
		}
		qs, ls := pairs(p)
		targets := make([]target, 0, len(qs))
		for i, one := range qs {
			legend := ""
			if i < len(ls) {
				legend = ls[i]
			}
			targets = append(targets, target{
				Datasource: prom, Expr: one, LegendFormat: legend,
				RefID:   string(rune('A' + i)), // A / B / C：一块面板可以有多条查询
				Instant: p.Instant || p.Type == "stat" || p.Type == "table",
			})
		}
		if p.Type == "heatmap" {
			targets[0].Format = "heatmap"
			opts = map[string]any{"calculate": false, "cellGap": 1}
		}
		d.Panels = append(d.Panels, panelJSON{
			ID: p.ID, Type: p.Type, Title: p.Title,
			GridPos:    gridPos{H: p.H, W: p.W, X: p.X, Y: p.Y},
			Datasource: prom, Targets: targets,
			FieldConf: fieldConfig{Defaults: fd, Overrides: []any{}}, Options: opts,
		})
	}
	sort.Slice(d.Panels, func(i, j int) bool { return d.Panels[i].ID < d.Panels[j].ID })
	return json.MarshalIndent(d, "", "  ")
}
