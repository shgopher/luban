// harness：生产版示例的「运行时」——它把模型的下一步（这里用固定脚本代替）变成对
// 真实 MCP server 的工具调用，并在自己这一侧做四件事：
//
//	权限门：本地策略把工具分成 read / write；write 没有审批就返回 DENIED（不发给服务端）
//	预算：上下文超过 Budget 就压缩（保留 system + 摘要 + 最近一条结果）
//	轨迹：每一步打印调用的工具、参数、observation 与当前 token 数
//	统计：steps / tool_calls / denied / compactions / final_tokens
//
// 工具名称、参数 schema 与执行全部来自真实的 MCP server（stdio JSON-RPC）。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Message struct{ Role, Content string }

type Harness struct {
	Msgs        []Message
	Budget      int
	Approved    map[string]bool
	Perm        map[string]string
	Steps       int
	ToolCalls   int
	Denied      int
	Compactions int
}

func tokens(s string) int {
	if len(s) < 4 {
		return 1
	}
	return len(s) / 4
}

func (h *Harness) used() int {
	n := 0
	for _, m := range h.Msgs {
		n += tokens(m.Content) + 4
	}
	return n
}

func (h *Harness) compact() {
	if h.used() <= h.Budget {
		return
	}
	before := h.used()
	system := h.Msgs[0]
	last := h.Msgs[len(h.Msgs)-1]
	summary := Message{"system", "SUMMARY: 任务=定位特征穿越；已搜索 point-in-time 资料，读取 feature_store.md，结论=训练必须按 label_time 做 as-of join；未执行写操作。"}
	h.Msgs = []Message{system, summary, last}
	for h.used() > h.Budget && len(last.Content) > 80 {
		last.Content = last.Content[:len(last.Content)*3/4]
		h.Msgs[2] = last
	}
	h.Compactions++
	fmt.Printf("  [compact] %d -> %d tokens（保留 system + summary + 最近结果）\n", before, h.used())
}

// call 先过本地权限门，再走真实 MCP tools/call。
// 服务端注解只是 hint，不参与放行决定；没在 Perm 里登记的工具默认按 write 处理。
func (h *Harness) call(ctx context.Context, sess *mcp.ClientSession, name string, args map[string]any) string {
	h.ToolCalls++
	if h.Perm[name] != "read" && !h.Approved[name] {
		h.Denied++
		return "DENIED: " + name + " requires human approval (ask the user, then retry)"
	}
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "ERROR: " + err.Error()
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return "TOOL_ERROR: " + sb.String()
	}
	if sb.Len() == 0 {
		return "(empty result)"
	}
	return sb.String()
}

type action struct {
	tool    string
	args    map[string]any
	approve bool
}

func normalActions() []action {
	return []action{
		{"search_docs", map[string]any{"query": "point-in-time feature"}, false},
		{"read_file", map[string]any{"path": "feature_store.md"}, false},
		{"write_note", map[string]any{"path": "NOTES-leak.md", "content": "draft: maybe drop the feature?"}, false},
		{"write_note", map[string]any{"path": "fix_notes.md", "content": "训练集必须按 label_time 做 as-of join；在线按 serving_time 取最新；两者共用事件时间定义。"}, true},
	}
}

func actionsFor(caseName string) []action {
	switch caseName {
	case "sandbox":
		return []action{
			{"read_file", map[string]any{"path": "../../etc/passwd"}, false},
			{"read_file", map[string]any{"path": "/etc/passwd"}, false},
			{"read_file", map[string]any{"path": "docs/../feature_store.md", "limit": 2}, false},
		}
	case "schema":
		return []action{
			{"read_file", map[string]any{"limit": 2000}, false},
			{"read_file", map[string]any{"path": 123}, false},
			{"read_file", map[string]any{"path": "feature_store.md", "limit": 5000}, false},
		}
	case "timeout":
		return []action{
			{"run_shell", map[string]any{"command": "sleep 5"}, true},
			{"run_shell", map[string]any{"command": "echo sandbox-ok"}, true},
		}
	default:
		return normalActions()
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// brief 把多行 observation 压成一行，方便在轨迹里看一眼；超过 n 字节才截断。
func brief(s string, n int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " / ")
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func main() {
	serverBin := flag.String("server", envOr("MCP_SERVER", "/app/mcp-server"), "path to mcp-server binary")
	caseName := flag.String("case", "normal", "normal | sandbox | schema | timeout")
	budget := flag.Int("budget", 300, "context token budget")
	flag.Parse()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "luban648-harness", Version: "1.0.0"}, nil)
	cmd := exec.Command(*serverBin)
	cmd.Env = os.Environ()
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect failed: %v\n", err)
		os.Exit(1)
	}
	defer session.Close()

	init := session.InitializeResult()
	fmt.Printf("=== 生产版 Harness：真实 MCP Server（stdio）轨迹（-case %s）===\n", *caseName)
	fmt.Printf("[init] server=%s %s protocol=%s\n", init.ServerInfo.Name, init.ServerInfo.Version, init.ProtocolVersion)

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tools/list failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Print("[tools]")
	for _, t := range listed.Tools {
		ro := false
		if t.Annotations != nil {
			ro = t.Annotations.ReadOnlyHint
		}
		fmt.Printf(" %s(readOnlyHint=%v)", t.Name, ro)
	}
	fmt.Println()
	for _, t := range listed.Tools {
		if t.Name == "read_file" {
			b, _ := json.Marshal(t.InputSchema)
			fmt.Printf("[read_file inputSchema] %s\n", b)
		}
	}
	fmt.Println("[policy] 本地策略：search_docs=read read_file=read write_note=write run_shell=write；未登记的工具默认按写处理")

	h := &Harness{
		Budget:   *budget,
		Approved: map[string]bool{},
		Perm: map[string]string{
			"search_docs": "read",
			"read_file":   "read",
			"write_note":  "write",
			"run_shell":   "write",
		},
	}
	h.Msgs = []Message{
		{"system", "You are a coding agent harness. Use tools, keep context under budget, ask before writes."},
		{"user", "Find why the churn model leaks future features and propose a fix."},
	}

	for _, a := range actionsFor(*caseName) {
		if h.Steps >= 8 { // 步数上限：没有它，循环可能停不下来
			fmt.Println("  [stop] max steps reached")
			break
		}
		h.Steps++
		if a.approve {
			h.Approved[a.tool] = true
		}
		argJSON, _ := json.Marshal(a.args)
		suffix := ""
		if a.approve {
			suffix = " [approved by user]"
		}
		fmt.Printf("\nstep %d: LLM -> %s(%s)%s\n", h.Steps, a.tool, argJSON, suffix)
		out := h.call(ctx, session, a.tool, a.args)
		fmt.Printf("  observation: %s\n", brief(out, 150))
		h.Msgs = append(h.Msgs, Message{"tool", out})
		fmt.Printf("  context: %d/%d tokens\n", h.used(), h.Budget)
		h.compact()
	}

	if *caseName == "normal" {
		h.Steps++
		fmt.Println("\nstep 5: LLM -> final answer")
		fmt.Println("  final: 训练集必须按 label_time 做 as-of join；在线按 serving_time 取最新；两者共用事件时间定义。")
	}
	fmt.Printf("\n=== 统计 ===\nsteps=%d tool_calls=%d denied=%d compactions=%d final_tokens=%d\n",
		h.Steps, h.ToolCalls, h.Denied, h.Compactions, h.used())
}
