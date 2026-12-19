// 66.9 消息操作与消息检索：原理版（纯标准库，不依赖数据库 / 搜索引擎）
//
// 用 4 条消息 + 一组“可叠加的操作”演示三件事：
//  1. 消息正文是只追加的日志，编辑/删除是叠加在 msg_id 上的状态，不改历史行；
//  2. 搜索是日志的“投影”（索引）：编辑要删旧词加新词，删除要过滤墓碑，越权要按成员表过滤；
//  3. 转发是新建一条消息、回复是加一个指针、收藏/置顶是用户侧的小列表。
package main

import (
	"fmt"
	"sort"
	"strings"
)

type msg struct {
	id          string
	conv        string
	from        string
	text        string
	ver         int
	deleted     bool
	replyTo     string
	forwardFrom string
}

type change struct {
	seq  int
	kind string
	id   string
}

func bigrams(s string) []string {
	r := []rune(strings.ReplaceAll(s, " ", ""))
	if len(r) < 2 {
		return []string{s}
	}
	out := make([]string, 0, len(r)-1)
	for i := 0; i+1 < len(r); i++ {
		out = append(out, string(r[i:i+2]))
	}
	return out
}

func main() {
	msgs := map[string]*msg{
		"m1": {id: "m1", conv: "g1", from: "u1", text: "合同已经发你了", ver: 1},
		"m2": {id: "m2", conv: "g1", from: "u1", text: "合同金额改一下", ver: 1},
		"m3": {id: "m3", conv: "g1", from: "u2", text: "收到合同", ver: 1},
	}
	members := map[string]map[string]bool{
		"g1": {"u1": true, "u2": true},
		"g2": {"u1": true, "u3": true},
	}
	index := map[string]map[string]bool{} // token -> msg_id 集合
	reindex := func(m *msg, add bool) {
		for _, tok := range bigrams(m.text) {
			if index[tok] == nil {
				index[tok] = map[string]bool{}
			}
			if add {
				index[tok][m.id] = true
			} else {
				delete(index[tok], m.id)
			}
		}
	}
	for _, id := range []string{"m1", "m2", "m3"} {
		reindex(msgs[id], true)
	}
	search := func(conv, uid, q string) []string {
		if !members[conv][uid] {
			return nil // 越权：先查成员表，再查索引
		}
		res := []string{}
		for id := range index[q] {
			m := msgs[id]
			if m.conv == conv && !m.deleted { // 过滤别的会话与墓碑
				res = append(res, id)
			}
		}
		sort.Strings(res)
		return res
	}
	fmt.Printf("初始：3 条消息，索引 token=%d 个；u1 在 g1 搜「合同」→ %v\n",
		len(index), search("g1", "u1", "合同"))

	// 操作 1：编辑 m2 —— 旧词下索引，新词上索引，版本 +1
	old := &msg{id: "m2", text: msgs["m2"].text}
	reindex(old, false) // 先用旧正文摘掉旧 token
	msgs["m2"].text = "合同金额改成 3 万"
	msgs["m2"].ver = 2
	reindex(msgs["m2"], true) // 再按新正文写入新 token
	fmt.Printf("编辑 m2：版本 v%d，搜「改一」→ %v，搜「3万」→ %v\n",
		msgs["m2"].ver, search("g1", "u1", "改一"), search("g1", "u1", "3万"))
	fmt.Printf("编辑后搜「合同」→ %v；日志总行数仍为 %d\n",
		search("g1", "u1", "合同"), len(msgs))

	// 操作 2：删除 m3 —— 墓碑过滤，索引仍在但搜索不可见
	msgs["m3"].deleted = true
	fmt.Printf("删除 m3（墓碑）：搜「合同」→ %v\n", search("g1", "u1", "合同"))

	// 操作 3：转发 m1 到 g2 —— 新建 m5，copy 正文并记来源
	msgs["m5"] = &msg{id: "m5", conv: "g2", from: "u1", text: msgs["m1"].text, ver: 1, forwardFrom: "m1"}
	reindex(msgs["m5"], true)
	fmt.Printf("转发 m1→g2 得 m5：g1 搜「合同」→ %v；g2 搜「合同」→ %v\n",
		search("g1", "u1", "合同"), search("g2", "u3", "合同"))

	// 操作 4：越权过滤 —— u3 不在 g1，搜不了 g1
	fmt.Printf("越权：u3 在 g1 搜「合同」→ %v（成员表先拦）\n", search("g1", "u3", "合同"))

	// 操作 5：回复 / 置顶 / 收藏 —— 都是指针，不复制正文
	msgs["m4"] = &msg{id: "m4", conv: "g1", from: "u2", text: "好的", ver: 1, replyTo: "m2"}
	reindex(msgs["m4"], true)
	pinned := map[string][]string{"g1": {"m1"}}
	favs := map[string][]string{"u2": {"m2"}}
	fmt.Printf("回复 m4→%s；置顶 g1=%v；收藏 u2=%v（改 m2 后收藏仍指向 m2，读最新版本 v%d）\n",
		msgs["m4"].replyTo, pinned["g1"], favs["u2"], msgs["m2"].ver)

	// 多端同步：一条操作日志，设备带游标拉增量
	log := []change{
		{1, "edit", "m2"}, {2, "delete", "m3"}, {3, "forward", "m5"},
		{4, "reply", "m4"}, {5, "pin", "m1"},
	}
	cursor := 3
	delta := []string{}
	for _, c := range log {
		if c.seq > cursor {
			delta = append(delta, fmt.Sprintf("%d:%s:%s", c.seq, c.kind, c.id))
		}
	}
	fmt.Printf("设备游标=%d 拉增量 → %v（%d 条）\n", cursor, delta, len(delta))
}
