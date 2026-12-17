// 行级 + 列级权限的最小实现：同一份 4 行订单，对比「应用层拼 SQL」与「策略编译 + 参数绑定」。
package main

import (
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

const ddl = `
CREATE TABLE orders (
  order_id TEXT, tenant_id TEXT, user_id TEXT, amount_cents INTEGER,
  phone TEXT, status TEXT, dt TEXT
);
INSERT INTO orders VALUES
 ('o1','t1','u1',10000,'13800000001','paid','2026-10-01'),
 ('o2','t1','u2',20000,'13800000002','paid','2026-10-01'),
 ('o3','t2','u3',30000,'13900000003','paid','2026-10-02'),
 ('o4','t2','u4',40000,'13900000004','refunded','2026-10-02');
`

const (
	mask  = "substr(phone,1,3) || '****' || substr(phone,8,4)"
	last4 = "'*******' || substr(phone,8,4)"
)

type policy struct {
	row   string
	cols  map[string]bool
	masks map[string]string
}

// 策略是数据：新增角色只加一行，不改引擎代码。
var policies = map[string]policy{
	"analyst": {row: "tenant", cols: set("order_id", "dt", "amount_cents", "status"),
		masks: map[string]string{"phone": mask}},
	"support": {row: "tenant", cols: set("order_id", "dt", "status"),
		masks: map[string]string{"phone": last4}},
	"finance": {row: "tenant", cols: set("order_id", "dt", "amount_cents", "status"),
		masks: map[string]string{"phone": "NULL"}},
	"admin": {row: "all", cols: set("order_id", "tenant_id", "dt", "amount_cents", "status"),
		masks: map[string]string{"phone": mask}},
}

// 只有白名单里的列名才会被拼进 SQL；所有值都走 ? 参数绑定。
var plainExpr = map[string]string{
	"phone": "phone", "order_id": "order_id", "tenant_id": "tenant_id",
	"dt": "dt", "amount_cents": "amount_cents", "status": "status",
}

type filter struct {
	col, op string
	val     any
}

type query struct {
	columns []string
	filters []filter
	limit   int
}

type deniedError struct{ msg string }

func (e deniedError) Error() string { return e.msg }

type engine struct {
	db    *sql.DB
	audit []string
}

func (e *engine) compile(role, sessionTenant string, q query) (string, []any, error) {
	p, ok := policies[role]
	if !ok {
		return "", nil, deniedError{fmt.Sprintf("未知角色 %s", role)}
	}
	if len(q.columns) == 0 {
		return "", nil, deniedError{"必须显式指定列（禁止 SELECT *）"}
	}
	for _, c := range q.columns {
		if !p.cols[c] && p.masks[c] == "" {
			return "", nil, deniedError{fmt.Sprintf("角色 %s 无权访问列 %s", role, c)}
		}
	}
	for _, f := range q.filters {
		if !p.cols[f.col] { // 掩码列不能过滤，否则会变成探测原值的预言机
			return "", nil, deniedError{fmt.Sprintf("角色 %s 无权按列 %s 过滤", role, f.col)}
		}
		if f.op != "=" && f.op != ">" && f.op != "<" && f.op != ">=" && f.op != "<=" {
			return "", nil, deniedError{fmt.Sprintf("不支持的操作符 %s", f.op)}
		}
	}

	selects := make([]string, 0, len(q.columns))
	for _, c := range q.columns {
		expr := plainExpr[c]
		if p.masks[c] != "" {
			expr = p.masks[c]
		}
		selects = append(selects, expr+" AS "+c)
	}
	var where []string
	var args []any
	if p.row == "tenant" {
		where = append(where, "tenant_id = ?")
		args = append(args, sessionTenant) // 租户来自会话，不接受调用方传参
	}
	for _, f := range q.filters {
		where = append(where, f.col+" "+f.op+" ?")
		args = append(args, f.val)
	}
	sqlText := "SELECT " + strings.Join(selects, ", ") + " FROM orders"
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	limit := q.limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	sqlText += " LIMIT ?"
	args = append(args, limit)
	return sqlText, args, nil
}

func (e *engine) run(role, tenant string, q query) ([][]any, error) {
	sqlText, args, err := e.compile(role, tenant, q)
	if err != nil {
		return nil, err
	}
	rows, err := e.db.Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, vals)
	}
	e.audit = append(e.audit, fmt.Sprintf("role=%s tenant=%s rows=%d cols=%v",
		role, tenant, len(out), q.columns))
	return out, nil
}

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func fmtVal(v any) string {
	if v == nil {
		return "NULL"
	}
	return fmt.Sprint(v)
}

func fmtRows(rows [][]any) string {
	var parts []string
	for _, r := range rows {
		vals := make([]string, len(r))
		for i, v := range r {
			vals[i] = fmtVal(v)
		}
		parts = append(parts, "["+strings.Join(vals, " ")+"]")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

type testCase struct {
	role, tenant string
	q            query
	want         int // -1 表示期望被拒绝
	wantPhone    string
}

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	defer db.Close()
	if _, err := db.Exec(ddl); err != nil {
		panic(err)
	}
	e := &engine{db: db}

	fmt.Println("=== A. 应用层拼接（错误示范）===")
	userInput := "amount_cents > 0 OR 1=1"
	leakSQL := "SELECT order_id, tenant_id FROM orders WHERE tenant_id='t1' AND " + userInput
	rows, err := db.Query(leakSQL)
	if err != nil {
		panic(err)
	}
	var leaked [][]any
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			panic(err)
		}
		leaked = append(leaked, []any{a, b})
	}
	rows.Close()
	// A 段是错误示范，直接查 db，不走 run 的审计包装。
	fmt.Printf("  t1 分析师传入 %q -> 返回 %d 行：%s\n", userInput, len(leaked), fmtRows(leaked))

	fmt.Println("\n=== B. 策略编译：同样的过滤，值走参数绑定 ===")
	got, err := e.run("analyst", "t1", query{
		columns: []string{"order_id", "amount_cents", "phone"},
		filters: []filter{{"amount_cents", ">", "0 OR 1=1"}},
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("  返回 %d 行（注入串被当成字符串值）\n", len(got))

	fmt.Println("\n=== 12 条验收用例 ===")
	cases := []testCase{
		{"analyst", "t1", query{columns: []string{"order_id", "amount_cents", "phone"}}, 2, "138****0001"},
		{"analyst", "t2", query{columns: []string{"order_id", "amount_cents", "phone"}}, 2, "139****0003"},
		{"analyst", "t1", query{columns: []string{"order_id"}, filters: []filter{{"amount_cents", ">", 15000}}}, 1, ""},
		{"analyst", "t1", query{columns: []string{"phone"}}, 2, "138****0002"},
		{"support", "t1", query{columns: []string{"order_id", "phone"}}, 2, "*******0001"},
		{"finance", "t1", query{columns: []string{"order_id", "amount_cents", "phone"}}, 2, ""},
		{"admin", "t1", query{columns: []string{"order_id", "tenant_id", "phone"}}, 4, "139****0004"},
		{"admin", "t1", query{columns: []string{"order_id"}, filters: []filter{{"status", "=", "paid"}}}, 3, ""},
		{"analyst", "t1", query{columns: []string{"tenant_id"}}, -1, ""},
		{"analyst", "t1", query{columns: []string{"*"}}, -1, ""},
		{"analyst", "t1", query{columns: []string{"order_id"}, filters: []filter{{"phone", "=", "13800000001"}}}, -1, ""},
		{"intern", "t1", query{columns: []string{"order_id"}}, -1, ""},
	}
	passed := 0
	for _, tc := range cases {
		got, err := e.run(tc.role, tc.tenant, tc.q)
		if err != nil {
			if _, ok := err.(deniedError); ok && tc.want == -1 {
				passed++
				fmt.Printf("  ✅ %-8s %-40s 期望 DENY -> 拒绝：%v\n", tc.role, fmt.Sprintf("%v", tc.q.columns), err)
			} else {
				fmt.Printf("  ❌ %-8s %-40s 期望 %d -> 错误：%v\n", tc.role, fmt.Sprintf("%v", tc.q.columns), tc.want, err)
			}
			continue
		}
		ok := len(got) == tc.want
		if ok && tc.wantPhone != "" {
			ok = false
			for _, r := range got {
				if len(r) > 0 && r[len(r)-1] == tc.wantPhone {
					ok = true
				}
			}
		}
		if ok {
			passed++
		}
		fmt.Printf("  %s %-8s %-40s 期望 %d -> %d 行\n",
			map[bool]string{true: "✅", false: "❌"}[ok], tc.role, fmt.Sprintf("%v", tc.q.columns), tc.want, len(got))
	}
	fmt.Printf("  通过 %d/%d\n", passed, len(cases))

	fmt.Println("\n=== finance 角色看到的 phone（无权限列返回 NULL）===")
	fin, _ := e.run("finance", "t1", query{columns: []string{"order_id", "phone"}})
	fmt.Printf("  %s\n", fmtRows(fin))

	fmt.Println("\n=== 生成的 SQL（analyst）===")
	sqlText, args, _ := e.compile("analyst", "t1", query{
		columns: []string{"order_id", "amount_cents", "phone"},
		filters: []filter{{"amount_cents", ">", 15000}},
	})
	fmt.Println("  " + sqlText)
	fmt.Printf("  params=%v\n", args)

	fmt.Println("\n=== 审计日志 ===")
	for _, a := range e.audit[len(e.audit)-4:] {
		fmt.Println("  " + a)
	}
}
