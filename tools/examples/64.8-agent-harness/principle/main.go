// 原理版：一个不依赖任何外部服务的 Agent Harness。
//
// 工具全是内存里的函数，模型用一段固定的 action 脚本代替；
// 重点看四件事：循环、权限门（审批）、上下文预算（压缩）、每一步的轨迹。
package main

import (
	"fmt"
	"strings"
)

type Message struct {
	Role, Content string
}

type Tool struct {
	Name string
	Perm string // "write" 需要人工审批；"" 表示只读
	Run  func(arg string) string
}

type Harness struct {
	Msgs        []Message
	Tools       map[string]Tool
	Budget      int
	Approved    map[string]bool
	Steps       int
	ToolCalls   int
	Denied      int
	Compactions int
}

// tokens 是教学用的粗估：4 字节算 1 个 token（真实 tokenizer 按模型不同）。
// 对中文来说 1 个汉字占 3 字节，会被估算成约 0.75 个 token，这里只求量级对。
func tokens(s string) int {
	if len(s) < 4 {
		return 1
	}
	return len(s) / 4
}

func (h *Harness) used() int {
	n := 0
	for _, m := range h.Msgs {
		n += tokens(m.Content) + 4 // +4 是每条消息的固定开销
	}
	return n
}

// compact 把上下文压回预算内：只保留 system、一条摘要、最近一条工具结果。
func (h *Harness) compact() {
	if h.used() <= h.Budget {
		return
	}
	before := h.used()
	system := h.Msgs[0]
	last := h.Msgs[len(h.Msgs)-1]
	summary := Message{"system", "SUMMARY: 任务=定位特征穿越；已搜索 point-in-time 资料，读取 feature_store.md，结论=训练必须按 label_time 做 as-of join；未执行写操作。"}
	h.Msgs = []Message{system, summary, last}
	// 摘要加最近结果还超预算时，把最近结果按 3/4 截短，直到放得下。
	for h.used() > h.Budget && len(last.Content) > 80 {
		last.Content = last.Content[:len(last.Content)*3/4]
		h.Msgs[2] = last
	}
	h.Compactions++
	fmt.Printf("  [compact] %d -> %d tokens（保留 system + summary + 最近结果）\n", before, h.used())
}

// call 是工具调用的唯一入口：先过权限门，没审批的写操作不发给工具，直接把拒绝当 observation 返回。
func (h *Harness) call(name, arg string) string {
	h.ToolCalls++
	t, ok := h.Tools[name]
	if !ok {
		return "ERROR: unknown tool " + name
	}
	if t.Perm == "write" && !h.Approved[name] {
		h.Denied++
		return "DENIED: " + name + " requires human approval"
	}
	return t.Run(arg)
}

func main() {
	h := &Harness{
		Budget:   300,
		Approved: map[string]bool{},
		Tools: map[string]Tool{
			"search": {"search", "", func(q string) string {
				return strings.Repeat("doc: point-in-time join uses label_time as the as-of boundary; ", 6)
			}},
			"read_file": {"read_file", "", func(p string) string {
				return strings.Repeat("feature_store.md: offline/online features must share one event-time definition; ", 10)
			}},
			"shell": {"shell", "write", func(cmd string) string {
				return "ok: " + cmd + " -> all tests passed"
			}},
		},
	}
	h.Msgs = []Message{
		{"system", "You are a coding agent harness. Use tools, keep context under budget, ask before writes."},
		{"user", "Find why the churn model leaks future features and propose a fix."},
	}

	// 模型每轮返回的 action 用固定脚本代替，循环本身是真的。
	actions := []struct {
		tool, arg string
		approve   bool
	}{
		{"search", "point-in-time feature", false},
		{"read_file", "feature_store.md", false},
		{"shell", "rm -rf /tmp/features", false},  // 危险写操作，未审批
		{"shell", "go test ./features/...", true}, // 用户批准后执行
	}

	fmt.Println("=== 原理版 Harness 轨迹（工具均为内存模拟，不执行真实命令）===")
	for _, a := range actions {
		if h.Steps >= 8 { // 步数上限：没有它，循环可能停不下来
			fmt.Println("  [stop] max steps reached")
			break
		}
		h.Steps++
		if a.approve {
			h.Approved["shell"] = true
		}
		fmt.Printf("\nstep %d: LLM -> %s(%q)\n", h.Steps, a.tool, a.arg)
		out := h.call(a.tool, a.arg)
		fmt.Printf("  observation: %.60s...\n", out)
		h.Msgs = append(h.Msgs, Message{"tool", out})
		fmt.Printf("  context: %d/%d tokens\n", h.used(), h.Budget)
		h.compact()
	}
	h.Steps++
	fmt.Println("\nstep 5: LLM -> final answer")
	fmt.Println("  final: 训练集必须按 label_time 做 as-of join；在线按 serving_time 取最新；两者共用事件时间定义。")
	fmt.Printf("\n=== 统计 ===\nsteps=%d tool_calls=%d denied=%d compactions=%d final_tokens=%d\n",
		h.Steps, h.ToolCalls, h.Denied, h.Compactions, h.used())
	fmt.Println("要点：工具调用是循环；写操作要审批；上下文超预算要压缩；每一步都留轨迹。")
}
