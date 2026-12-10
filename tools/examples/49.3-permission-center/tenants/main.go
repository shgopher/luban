// 49.3 多租户策略分片：每租户一份导出文件 + 一个独立 Enforcer + 路由层域校验。
//
// 与 prod/main.go 的差别不是“再跑一遍 casbin”，而是回答三个运维问题：
//  1. 一个进程里同时跑多个租户的 enforcer，内存里到底有几份策略？
//  2. 客户端把 t-002 的请求送进 t-001 的 enforcer 会怎样？路由层能不能先拦住？
//  3. 只重载 t-002 时，t-001 的快照会不会被“顺手”换掉？
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/casbin/casbin/v2"
)

type policyStat struct {
	P, G    int
	Total   int
	Version string // 内存策略的内容哈希，不是数据库版本号
}

type tenantState struct {
	id   string
	file string // 热更新用的临时副本
	e    *casbin.Enforcer
	stat policyStat
}

func snapshot(e *casbin.Enforcer) policyStat {
	p, _ := e.GetPolicy()
	g, _ := e.GetGroupingPolicy()
	h := sha256.New()
	fmt.Fprintf(h, "p=%d g=%d\n", len(p), len(g))
	for _, row := range p {
		fmt.Fprintf(h, "p|%s\n", strings.Join(row, "|"))
	}
	for _, row := range g {
		fmt.Fprintf(h, "g|%s\n", strings.Join(row, "|"))
	}
	return policyStat{
		P:       len(p),
		G:       len(g),
		Total:   len(p) + len(g),
		Version: "v-" + hex.EncodeToString(h.Sum(nil))[:8],
	}
}

type router struct {
	modelPath string
	tenants   map[string]*tenantState
	order     []string
}

func (rt *router) statOf(id string) policyStat {
	return rt.tenants[id].stat
}

func (rt *router) totalPolicies() int {
	n := 0
	for _, id := range rt.order {
		n += rt.tenants[id].stat.Total
	}
	return n
}

// enforce 是路由 + 判定的唯一入口。先校验域，再决定进哪个 enforcer。
// 如果只做 map[dom] 查表而不再校验，一次错误的 dom 参数就会让 t-002 的请求
// 落到 t-001 的 enforcer 上；casbin 的 r.dom == p.dom 可能碰巧返回 false，
// 那是运气，不是隔离。
func (rt *router) enforce(tenant, sub, dom, obj, act string) (bool, string) {
	st, ok := rt.tenants[tenant]
	if !ok {
		return false, fmt.Sprintf("拒绝：租户 %s 没有 enforcer", tenant)
	}
	if dom != tenant {
		return false, fmt.Sprintf("拒绝：请求域 %s ≠ enforcer 租户 %s（路由层短路，不进判定）", dom, tenant)
	}
	allowed, err := st.e.Enforce(sub, dom, obj, act)
	if err != nil {
		return false, "enforce error: " + err.Error()
	}
	return allowed, fmt.Sprintf("enforcer[%s] %s", tenant, st.stat.Version)
}

// newRouter 把导出的 CSV 复制到临时目录再加载：热更新实验只改副本，
// 导出文件保持原样，脚本反复跑不会互相污染。
func newRouter(policyDir, modelPath string) (*router, func(), error) {
	entries, err := os.ReadDir(policyDir)
	if err != nil {
		return nil, nil, err
	}
	var tenants []string
	for _, en := range entries {
		name := en.Name()
		if en.IsDir() || !strings.HasPrefix(name, "policy-") || !strings.HasSuffix(name, ".csv") {
			continue
		}
		tenants = append(tenants, strings.TrimSuffix(strings.TrimPrefix(name, "policy-"), ".csv"))
	}
	sort.Strings(tenants)
	if len(tenants) < 2 {
		return nil, nil, fmt.Errorf("%s 下至少要有两个 policy-<tenant>.csv，实际 %d 个", policyDir, len(tenants))
	}

	tmp, err := os.MkdirTemp("", "49.3-tenants-hot-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }

	rt := &router{modelPath: modelPath, tenants: map[string]*tenantState{}, order: tenants}
	for _, t := range tenants {
		src := filepath.Join(policyDir, "policy-"+t+".csv")
		dst := filepath.Join(tmp, "policy-"+t+".csv")
		body, err := os.ReadFile(src)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if err := os.WriteFile(dst, body, 0o644); err != nil {
			cleanup()
			return nil, nil, err
		}
		e, err := casbin.NewEnforcer(modelPath, dst)
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("加载 %s: %w", src, err)
		}
		rt.tenants[t] = &tenantState{id: t, file: dst, e: e, stat: snapshot(e)}
	}
	return rt, cleanup, nil
}

func fileSHA256(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "read-error"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type testCase struct {
	tenant, sub, dom, obj, act string
	want                       bool
	why                        string
}

func main() {
	policyDir := flag.String("dir", ".", "policy-<tenant>.csv 所在目录")
	modelPath := flag.String("model", "model.conf", "casbin 模型文件")
	flag.Parse()

	rt, cleanup, err := newRouter(*policyDir, *modelPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "启动失败：", err)
		os.Exit(1)
	}
	defer cleanup()

	fail := 0
	check := func(label string, got, want bool, detail string) {
		verdict := "PASS"
		if got != want {
			verdict = "FAIL"
			fail++
		}
		fmt.Printf("  %-4s want=%-5v got=%-5v %-34s %s\n", verdict, want, got, label, detail)
	}

	fmt.Println("== ⓪ 加载租户分片（每租户一个独立 Enforcer）")
	fmt.Printf("模型：%s（r = sub, dom, obj, act；g = _, _, _）\n", *modelPath)
	fmt.Printf("策略目录：%s（已复制到临时副本，热更新只改副本）\n", *policyDir)
	for _, t := range rt.order {
		st := rt.tenants[t]
		fmt.Printf("  %s  policy-%s.csv  p=%d g=%d total=%d  %s\n",
			t, t, st.stat.P, st.stat.G, st.stat.Total, st.stat.Version)
	}
	fmt.Printf("内存里 enforcer 个数 = %d；策略总条数 = %d（各租户相加，没有全局共享快照）\n",
		len(rt.order), rt.totalPolicies())

	fmt.Println("\n== ① 判定与路由：四条必验 + 四条对照")
	fmt.Println("  结果 want  got   请求                               说明")
	cases := []testCase{
		{"t-001", "u-alice", "t-001", "order", "refund", true, "t-001 manager 有退款"},
		{"t-002", "u-carol", "t-002", "order", "refund", false, "t-002 manager 没有退款"},
		{"t-001", "u-alice", "t-002", "order", "refund", false, "域≠enforcer 租户，路由拒绝"},
		{"t-002", "u-alice", "t-002", "order", "read", false, "t-002 无 alice 的 g 行，主体不可见"},
		{"t-002", "u-carol", "t-002", "order", "update", true, "t-002 manager 有更新"},
		{"t-001", "u-alice", "t-001", "invoice", "read", false, "t-001 manager 无发票读"},
		{"t-001", "u-frank", "t-001", "report", "export", false, "权限码全局存在，t-001 未授出"},
		{"t-002", "u-erin", "t-002", "report", "export", true, "t-002 admin 授出 report:export"},
	}
	for _, c := range cases {
		got, route := rt.enforce(c.tenant, c.sub, c.dom, c.obj, c.act)
		check(fmt.Sprintf("%s %s %s:%s", c.sub, c.dom, c.obj, c.act), got, c.want, c.why+" | "+route)
	}

	fmt.Println("\n== ② 热更新隔离：只改并重载 t-002")
	t1, t2 := rt.tenants["t-001"], rt.tenants["t-002"]
	oldT1, oldT2 := t1.stat, t2.stat
	t1FileHashBefore := fileSHA256(t1.file)
	t1PtrBefore := fmt.Sprintf("%p", t1.e)
	t2PtrBefore := fmt.Sprintf("%p", t2.e)
	fmt.Printf("  变更前：t-001 total=%d %s；t-002 total=%d %s\n",
		oldT1.Total, oldT1.Version, oldT2.Total, oldT2.Version)
	carolBefore := must(rt.enforce("t-002", "u-carol", "t-002", "order", "refund"))
	aliceBefore := must(rt.enforce("t-001", "u-alice", "t-001", "order", "refund"))
	bobBefore := must(rt.enforce("t-001", "u-bob", "t-001", "order", "refund"))
	fmt.Printf("  变更前 t-002 carol 退款 = %v；t-001 alice 退款 = %v；t-001 bob 退款 = %v\n",
		carolBefore, aliceBefore, bobBefore)

	line := "p, manager, t-002, order, refund\n"
	f, err := os.OpenFile(t2.file, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "追加 t-002 策略失败：", err)
		os.Exit(1)
	}
	if _, err := f.WriteString(line); err != nil {
		fmt.Fprintln(os.Stderr, "追加 t-002 策略失败：", err)
		os.Exit(1)
	}
	_ = f.Close()
	fmt.Printf("  已向 t-002 副本追加：%s", line)

	got, route := rt.enforce("t-002", "u-carol", "t-002", "order", "refund")
	check("未重载 t-002 carol 退款", got, false, "进程内仍是旧快照 | "+route)

	if err := t2.e.LoadPolicy(); err != nil {
		fmt.Fprintf(os.Stderr, "t-002 LoadPolicy 失败：%v（生产上必须保留旧快照并告警）\n", err)
		os.Exit(1)
	}
	t2.stat = snapshot(t2.e)
	fmt.Println("  已执行 t-002.e.LoadPolicy()（没有碰 t-001 的 enforcer）")

	afterT1 := snapshot(t1.e)
	afterT1FileHash := fileSHA256(t1.file)
	fmt.Printf("  变更后：t-001 total=%d %s；t-002 total=%d %s\n",
		afterT1.Total, afterT1.Version, t2.stat.Total, t2.stat.Version)
	fmt.Printf("  版本号：t-001 %s → %s（不变=%v）；t-002 %s → %s（变=%v）\n",
		oldT1.Version, afterT1.Version, oldT1.Version == afterT1.Version,
		oldT2.Version, t2.stat.Version, oldT2.Version != t2.stat.Version)
	fmt.Printf("  t-001 策略文件 sha256 前后一致 = %v\n", t1FileHashBefore == afterT1FileHash)
	fmt.Printf("  enforcer 对象指针：t-001 %s / t-002 %s；重载前后仍是同一对象 = %v\n",
		t1PtrBefore, t2PtrBefore,
		fmt.Sprintf("%p", t1.e) == t1PtrBefore && fmt.Sprintf("%p", t2.e) == t2PtrBefore)
	t1.stat = afterT1

	carolAfter := must(rt.enforce("t-002", "u-carol", "t-002", "order", "refund"))
	aliceAfter := must(rt.enforce("t-001", "u-alice", "t-001", "order", "refund"))
	frankAfter := must(rt.enforce("t-001", "u-frank", "t-001", "report", "export"))
	check("重载后 t-002 carol 退款生效", carolAfter, true, "新增行只在 t-002 快照")
	check("重载后 t-001 alice 退款不变", aliceAfter, true, "t-001 未被重载")
	check("t-002 新授权未漏进 t-001", frankAfter, false, "t-001 report:export 仍拒绝")
	fmt.Printf("  内存里 enforcer 个数仍 = %d；策略总条数 = %d（t-001 未增，t-002 +1）\n",
		len(rt.order), rt.totalPolicies())

	fmt.Println("\n== ③ 命名空间隔离与“一份快照 vs N 份快照”")
	fmt.Println("  - 每个 Enforcer 只加载一个租户的 CSV：t-001 与 t-002 的 g 行互不可见，")
	fmt.Println("    t-002 新增 p 行不会出现在 t-001 的 GetPolicy() 里。")
	fmt.Println("  - 路由层先校验 dom == enforcer 租户。只靠 matcher 的 r.dom == p.dom 不够：")
	fmt.Println("    请求进错 enforcer 时，false 是碰巧，不是隔离。")
	fmt.Println("  - 一份快照（单 enforcer + dom）：省内存、一次加载；代价是每次判定扫全部租户策略，")
	fmt.Println("    租户越多单次越慢，且所有租户共享同一个重载失败面。")
	fmt.Println("  - N 份快照（本示例）：判定只看本租户，故障/重载互不影响；代价是内存 ×N、")
	fmt.Println("    加载和热更新 ×N，租户上千时连接池、版本号对账、导出任务都会变成运维负担。")

	if fail != 0 {
		fmt.Printf("\n%d 条断言失败\n", fail)
		os.Exit(1)
	}
	fmt.Println("\n全部断言通过（PASS）")
}

func must(ok bool, _ string) bool { return ok }
