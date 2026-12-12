// 生产版：真实的 gqlgen v0.17.98 服务 + 四道护栏（深度 / 成本 / introspection / persisted query）
// + 「可退」开关 + 与 REST 的实测对比端点。
//
// 运行：
//
//	go run . -preload=false -latency 3   # 裸 resolver 模式（N+1）
//	go run . -preload=true  -latency 3   # 批量合并模式（1 次下游）
//
// 然后按 README.md 里的 curl 逐条验证。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"embed"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"graphql73/graph"

	"github.com/99designs/gqlgen/graphql/handler"
	gqlparser "github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

//go:embed schema.graphqls
var schemaFS embed.FS

const (
	maxDepth      = 5   // 深度护栏：超过 5 层直接拒绝
	maxCost       = 600 // 成本护栏：字段成本合计超过 600 拒绝（orders(first) 的 first 计入成本）
	listWeightMax = 100 // 列表字段权重上限：first 再大也按 100 算
)

func main() {
	preload := flag.Bool("preload", false, "true=orders resolver 批量取下单人（1 次下游）；false=字段级 resolver 逐条取（N+1）")
	latency := flag.Int("latency", 3, "每次模拟下游调用的延迟（毫秒）")
	persisted := flag.Bool("persisted", false, "true=只放行已登记的查询（persisted query 白名单）")
	fallback := flag.Bool("fallback", false, "true=GraphQL 离线模式：一律 501，让网关把流量切回 REST")
	addr := flag.String("addr", "127.0.0.1:18090", "监听地址")
	flag.Parse()

	rsv := &graph.Resolver{PreloadUsers: *preload, UserLatencyMs: *latency}

	schemaSrc, err := schemaFS.ReadFile("schema.graphqls")
	if err != nil {
		log.Fatal(err)
	}
	gqlSchema, gerr := gqlparser.LoadSchema(&ast.Source{Name: "schema.graphqls", Input: string(schemaSrc)})
	if gerr != nil {
		log.Fatal(gerr)
	}

	gqlHandler := handler.NewDefaultServer(graph.NewExecutableSchema(graph.Config{Resolvers: rsv}))

	persistedStore := map[string]string{} // sha256 → 人类可读名字；真实实现放数据库，带版本

	mux := http.NewServeMux()

	// ---------- GraphQL 入口 + 四道护栏 ----------
	mux.HandleFunc("/graphql", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("content-type", "application/json")

		// 护栏 0（可退）：GraphQL 整体下线，网关把流量切回 REST
		if *fallback {
			w.Header().Set("x-fallback", "rest-v1")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, `{"errors":[{"message":"graphql offline, fallback to REST: use /rest/orders + /rest/users/{id}"}],"data":null}`)
			return
		}

		body, err := io.ReadAll(io.LimitReader(req.Body, 64<<10))
		if err != nil {
			http.Error(w, `{"errors":[{"message":"read body"}]}`, http.StatusBadRequest)
			return
		}
		var in struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.Query) == "" {
			http.Error(w, `{"errors":[{"message":"body must be {\"query\": \"...\"}"}]}`, http.StatusBadRequest)
			return
		}

		// 护栏 1：persisted query 白名单（开了就只认登记过的查询）
		if *persisted {
			sum := sha256.Sum256([]byte(in.Query))
			if _, ok := persistedStore[hex.EncodeToString(sum[:])]; !ok {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprintf(w, `{"errors":[{"message":"query not persisted; register it first (sha256=%s)"}],"data":null}`, hex.EncodeToString(sum[:]))
				return
			}
		}

		// 解析查询（深度 / 成本 / introspection 三道护栏共用这一次解析）
		q, perr := parser.ParseQuery(&ast.Source{Input: in.Query})
		if perr != nil {
			http.Error(w, fmt.Sprintf(`{"errors":[{"message":"parse: %v"}]}`, perr), http.StatusBadRequest)
			return
		}
		if verr := validator.Validate(gqlSchema, q); len(verr) > 0 {
			http.Error(w, fmt.Sprintf(`{"errors":[{"message":"validate: %s"}]}`, verr.Error()), http.StatusBadRequest)
			return
		}

		// 护栏 2：深度。超过 maxDepth 直接拒绝 —— 不给下游任何被解析的机会
		depth, deepPath := maxQueryDepth(q.Operations)
		if depth > maxDepth {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"errors":[{"message":"query depth %d exceeds limit %d at %s"}],"data":null}`, depth, maxDepth, deepPath)
			return
		}

		// 护栏 3：成本。orders(first) 的 first 直接乘进子树成本
		cost := queryCost(q.Operations, maxDepth)
		if cost > maxCost {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"errors":[{"message":"query cost %d exceeds limit %d; shrink first or reduce fields"}],"data":null}`, cost, maxCost)
			return
		}

		// 护栏 4：introspection。生产默认关掉 —— __schema 会把整个 schema 摆给探测者
		if introspectionUsed(q.Operations) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"errors":[{"message":"introspection (__schema/__type) is disabled in production"}],"data":null}`)
			return
		}

		// 四道护栏都过了，才放行给 gqlgen 执行
		req.Body = io.NopCloser(strings.NewReader(string(body)))
		gqlHandler.ServeHTTP(w, req)
	})

	// ---------- 无护栏直通：gqlgen 默认行为对照（正文 C5 用它说明静态错误的默认状态码） ----------
	mux.HandleFunc("/graphql/raw", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("content-type", "application/json")
		gqlHandler.ServeHTTP(w, req)
	})

	// ---------- 下游计数：观测 N+1 与批量合并的真实差别 ----------
	mux.HandleFunc("/downstats", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("content-type", "application/json")
		if req.URL.Query().Get("reset") == "1" {
			rsv.ResetCalls()
		}
		fmt.Fprintf(w, `{"downstream_calls":%d,"preload":%t}`, rsv.Calls(), rsv.PreloadUsers)
	})

	// ---------- REST 对照端点：同样的「订单页」，REST 要 1+N 次请求 ----------
	mux.HandleFunc("/rest/orders", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("content-type", "application/json")
		type row struct {
			ID         string `json:"id"`
			TotalCents int    `json:"totalCents"`
			Status     string `json:"status"`
			UserID     string `json:"userId"`
		}
		rows := make([]row, 0, 100)
		for i := 0; i < 100; i++ {
			rows = append(rows, row{ID: fmt.Sprintf("o-%03d", i), TotalCents: (i + 1) * 999, Status: "paid",
				UserID: fmt.Sprintf("u-%03d", i)})
		}
		fmt.Fprintf(w, `{"orders":[`)
		for i, r := range rows {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			b, _ := json.Marshal(r)
			w.Write(b)
		}
		fmt.Fprintf(w, `]}`)
	})

	mux.HandleFunc("/rest/users/", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("content-type", "application/json")
		rsv.CallDown()
		id := strings.TrimPrefix(req.URL.Path, "/rest/users/")
		u := graph.UserByID(id)
		fmt.Fprintf(w, `{"id":%q,"name":%q,"friends":[]}`, u.ID, u.Name)
	})

	log.Printf("listening %s  preload=%t latency=%dms persisted=%t fallback=%t",
		*addr, *preload, *latency, *persisted, *fallback)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// ---------- 深度 / 成本 / introspection 的实现 ----------
// 三个检查都遍历同一棵查询 AST。真实项目可以直接用社区的 graphql-depth-limit /
// graphql-cost-analysis（JS）或 gqlgen 生态的 complexity 扩展；这里手写是为了让你看清判据。

// maxQueryDepth 返回最深的字段嵌套层数（从根字段算 1）与最深路径名。
func maxQueryDepth(ops []*ast.OperationDefinition) (int, string) {
	best, path := 0, ""
	var walk func(sels ast.SelectionSet, d int, prefix string)
	walk = func(sels ast.SelectionSet, d int, prefix string) {
		for _, sel := range sels {
			switch s := sel.(type) {
			case *ast.Field:
				name := s.Name
				if name == "__schema" || name == "__type" || name == "__typename" { // 元字段不计深度
					continue
				}
				nd := d + 1
				p := prefix + "." + name
				if nd > best {
					best, path = nd, p
				}
				walk(s.SelectionSet, nd, p)
			case *ast.InlineFragment:
				walk(s.SelectionSet, d, prefix)
			case *ast.FragmentSpread:
				// 演示里没有命名 fragment；真实实现要带上 FragmentDefinitions
			}
		}
	}
	for _, op := range ops {
		walk(op.SelectionSet, 0, op.Name)
	}
	return best, path
}

// queryCost：每个字段 1 分；列表字段的权重 = min(first, listWeightMax)，friends 固定 10；
// 字段的整棵子树成本乘上它的权重。递归深度封顶在 maxDepth，防止成本计算本身被深查询拖死。
func queryCost(ops []*ast.OperationDefinition, depthCap int) int {
	var walk func(sels ast.SelectionSet, factor int, d int) int
	walk = func(sels ast.SelectionSet, factor int, d int) int {
		if d >= depthCap {
			return 0
		}
		total := 0
		for _, sel := range sels {
			f, ok := sel.(*ast.Field)
			if !ok {
				continue
			}
			w := 1
			if f.Definition != nil && f.Definition.Type.Elem != nil { // 列表字段
				w = 10
				if f.Name == "orders" { // first 参数直接决定订单列表的真实成本
					if a := f.Arguments.ForName("first"); a != nil {
						if v, err := strconv.Atoi(a.Value.String()); err == nil {
							w = v
						}
					}
					if w > listWeightMax {
						w = listWeightMax
					}
				}
			}
			total += factor * (w + w*walk(f.SelectionSet, 1, d+1))
		}
		return total
	}
	total := 0
	for _, op := range ops {
		total += walk(op.SelectionSet, 1, 0)
	}
	return total
}

// introspectionUsed：查询里有没有 __schema / __type。
func introspectionUsed(ops []*ast.OperationDefinition) bool {
	for _, op := range ops {
		var walk func(sels ast.SelectionSet) bool
		walk = func(sels ast.SelectionSet) bool {
			for _, sel := range sels {
				if f, ok := sel.(*ast.Field); ok {
					if f.Name == "__schema" || f.Name == "__type" {
						return true
					}
					if walk(f.SelectionSet) {
						return true
					}
				}
			}
			return false
		}
		if walk(op.SelectionSet) {
			return true
		}
	}
	return false
}

