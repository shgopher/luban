// 66-overview 六笔账：把 66.1–66.6 每节原理版的同一组输入搬进一个只用 Go 标准库的程序。
// 不读文件、不联网、不取系统时间；同一份代码每次输出逐字一致。
package main

import (
	"fmt"
	"math"
	"strings"
)

func main() {
	fmt.Println("第 66 章 即时通信与音视频 · 六笔账（与 66.1–66.6 每节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1]  " + account1Gateway())
	fmt.Println("[2]  " + account2Delivery())
	fmt.Println("[3]  " + account3Sync())
	fmt.Println("[4]  " + account4Media())
	fmt.Println("[5]  " + account5Group())
	fmt.Println("[6]  " + account6HLS())
	fmt.Println()
	fmt.Println("六行都来自同一套输入：把它们连起来读，就是从「连接怎么找到人」到「画面怎么按时送到观众眼前」的一条即时通信与音视频链路。")
}

// ---------- [1] 66.1 长连接网关：三级路由查找与连接内存 ----------

type gateway struct {
	id    string
	conns map[string]bool
	cache map[string]string
}

func account1Gateway() string {
	routes := map[string]string{"u1": "gw1", "u2": "gw2", "u3": "gw1"} // 共享路由表（生产里是 Redis）
	redisLookups := 0
	gw2 := &gateway{id: "gw2", conns: map[string]bool{"u2": true}, cache: map[string]string{}}
	lookup := func(uid string) string {
		if gw2.conns[uid] { // 本机就有连接
			return gw2.id
		}
		if gw, ok := gw2.cache[uid]; ok { // 本地缓存命中
			return gw
		}
		redisLookups++ // 只有未命中才查一次共享路由表，并写回缓存
		gw := routes[uid]
		gw2.cache[uid] = gw
		return gw
	}
	send := []string{"u1", "u2", "u3", "u1", "u1", "u3", "u2", "u1", "u3", "u2"}
	trace := make([]int, 0, len(send))
	for _, uid := range send {
		lookup(uid)
		trace = append(trace, redisLookups)
	}
	routes["u1"] = "gw2" // 注册新连接后广播失效通知
	delete(gw2.cache, "u1")
	after := lookup("u1")

	const (
		heap4K  = 29405  // 4KB 读写缓冲时每连接 Go 堆（字节）
		heap64K = 159697 // 64KB 读写缓冲时每连接 Go 堆（字节）
		conns   = 100000 // 单机 10 万连接
	)
	gib4 := float64(heap4K*conns) / (1 << 30)
	gib64 := float64(heap64K*conns) / (1 << 30)
	return fmt.Sprintf("10 条消息查共享路由表 lookups=%s，u1 迁到 gw2 失效后 next→%s lookups=%d（无缓存要查 11 次）；每连接 Go 堆 4KB=%s B、64KB=%s B（%.1f 倍），10 万连接 %.2f GiB→%.2f GiB",
		joinInts(trace), after, redisLookups, commas(heap4K), commas(heap64K),
		float64(heap64K)/float64(heap4K), gib4, gib64)
}

// ---------- [2] 66.2 消息可靠投递：上行幂等 + 连续前缀游标 ----------

func account2Delivery() string {
	type stored struct {
		msgID string
		seq   int
	}
	var table []stored
	dedupe := map[string]string{} // client_msg_id -> msg_id
	seq := 0
	send := func(clientMsgID string) (string, int) {
		if id, ok := dedupe[clientMsgID]; ok { // 重发：命中幂等键，返回第一条，不消耗 seq
			for _, m := range table {
				if m.msgID == id {
					return m.msgID, m.seq
				}
			}
		}
		seq++
		id := fmt.Sprintf("m-%d", seq)
		dedupe[clientMsgID] = id
		table = append(table, stored{id, seq})
		return id, seq
	}
	id1, s1 := send("cmid-1")
	id2, s2 := send("cmid-1")
	id3, s3 := send("cmid-2")

	got := map[int]bool{}
	cursor := 0
	trace := make([]string, 0, 3)
	for _, arrived := range []int{2, 1, 3} {
		got[arrived] = true
		for got[cursor+1] { // 游标只沿「从 1 开始一条不断」的连续前缀推进
			cursor++
		}
		trace = append(trace, fmt.Sprintf("到达 %d→cursor=%d", arrived, cursor))
	}
	return fmt.Sprintf("first=%s/%d resend=%s/%d next=%s/%d seq=%d rows=%d；%s（缺口没补上游标不跳）",
		id1, s1, id2, s2, id3, s3, seq, len(table), strings.Join(trace, "、"))
}

// ---------- [3] 66.3 多端同步：每设备游标 + 已读 max 合并 + 全量/增量分界 ----------

type device struct {
	cursor int
	got    map[int]bool
	seen   map[int]bool
}

func (d *device) apply(page []int) int {
	for _, seq := range page {
		if d.seen[seq] {
			continue // 同一条又来一次：丢弃
		}
		d.seen[seq] = true
		d.got[seq] = true
	}
	for d.got[d.cursor+1] {
		d.cursor++
	}
	return d.cursor
}

func account3Sync() string {
	newDev := func() *device { return &device{got: map[int]bool{}, seen: map[int]bool{}} }
	phone, pad := newDev(), newDev()
	phoneTrace := []string{}
	for _, page := range [][]int{{2, 1, 2}, {4}, {3, 4}, {5}} {
		phoneTrace = append(phoneTrace, fmt.Sprint(phone.apply(page)))
	}
	padTrace := []string{}
	for _, page := range [][]int{{1, 2}, {4, 5}, {3}} {
		padTrace = append(padTrace, fmt.Sprint(pad.apply(page)))
	}
	serverRead := 0
	markRead := func(reported int) int {
		if reported > serverRead {
			serverRead = reported
		}
		return serverRead
	}
	firstRead := markRead(4)
	secondRead := markRead(2) // 乱序/重试带回的旧值

	const (
		fullBytes      = 14979131 // 10 万条历史消息全量 JSON
		offlineChanges = 1800     // 断线 1 小时增量：0.5 条/秒 × 3600 秒
		incBytes       = 424866   // 这 1800 条变更的增量响应字节数
	)
	perChange := float64(incBytes) / float64(offlineChanges)
	breakEven := int(float64(fullBytes) / perChange)
	breakEvenHours := float64(breakEven) / 0.5 / 3600
	change72h := 129600
	bytes72h := 30904066
	return fmt.Sprintf("d_phone 游标 %s、d_pad 游标 %s；已读上报 4 后回退的 2 被 max 合并，read_seq=%d→%d；全量 %s B，1h 增量 %s B（%.0f B/条，%.1f×），分界 %s 条≈%.1fh，72h %s 条 %s B=%.2f%% → 应改走全量快照",
		strings.Join(phoneTrace, "→"), strings.Join(padTrace, "→"), firstRead, secondRead,
		commas(fullBytes), commas(incBytes), perChange, float64(fullBytes)/float64(incBytes),
		commas(breakEven), breakEvenHours, commas(change72h), commas(bytes72h),
		float64(bytes72h)/float64(fullBytes)*100)
}

// ---------- [4] 66.4 音视频：信令状态机 + 三种拓扑的带宽账 ----------

type call struct {
	state, by, reason string
	seq               int
}

func account4Media() string {
	calls := map[string]*call{}
	apply := func(typ, id string, seq int, device string) string {
		c, ok := calls[id]
		if !ok {
			if typ != "invite" {
				return "忽略：未知 call_id"
			}
			calls[id] = &call{state: "CALLING", by: "u_1001", seq: seq}
			return "CALLING 新通话已创建"
		}
		if seq <= c.seq {
			return c.state + " 旧 seq 丢弃"
		}
		c.seq = seq
		switch typ {
		case "invite":
			return c.state + " 幂等：返回已有状态，不新建"
		case "ringing":
			if c.state == "CALLING" {
				c.state = "RINGING"
				return "RINGING 被叫开始振铃"
			}
			return c.state + " 状态不允许 ringing"
		case "answer":
			if c.state != "RINGING" {
				return c.state + " 409 已被 " + c.by + " 接听"
			}
			c.state, c.by = "CONNECTING", device
			return "CONNECTING 设备 " + device + " 抢答成功"
		case "hangup":
			c.state, c.reason = "ENDED", "hangup"
			return "ENDED 归档，封口"
		case "timeout":
			c.state, c.reason = "ENDED", "ring_timeout"
			return "ENDED RINGING 超时，自动 cancel"
		}
		return "未知消息，忽略"
	}
	msgs := [][4]interface{}{
		{"invite", "c_1", 1, ""}, {"invite", "c_1", 2, ""}, {"ringing", "c_1", 3, ""},
		{"answer", "c_1", 4, "dev-A"}, {"answer", "c_1", 5, "dev-B"}, {"answer", "c_1", 2, "dev-B"},
		{"hangup", "c_1", 6, ""}, {"invite", "c_2", 1, ""}, {"ringing", "c_2", 2, ""},
		{"timeout", "c_2", 3, ""},
	}
	for _, m := range msgs {
		apply(m[0].(string), m[1].(string), m[2].(int), m[3].(string))
	}

	const rate = 3.0 // 1080p30 单路 3 Mbps
	hourGB := func(mbps float64) float64 { return mbps * 1e6 / 8 * 3600 / 1e9 }
	n := 9
	sfuIn := float64(n) * rate
	sfuOut := float64(n*(n-1)) * rate
	mcuOut := float64(n) * rate
	oneIn := float64(2) * rate
	oneOut := float64(2*(2-1)) * rate
	costSFU := hourGB(sfuOut) * 0.70 // 公网出流量 0.70 元/GB（公开报价量级）
	costMCU := hourGB(mcuOut) * 0.70
	p2p4 := float64(4-1) * rate
	return fmt.Sprintf("信令 10 条→%d 通（c_1=%s(%s, answered_by=%s)、c_2=%s(%s)），重复 answer 409、旧 seq 丢弃；1080p@3Mbps：9 人 SFU 入口 %.0f/出口 %.0f/合计 %.0f Mbps（1v1 出口 %.0f 的 %.1f×，合计 %.0f 的 %.1f×，%.2f 元/h），MCU 出口 %.0f/合计 %.0f Mbps（%.2f 元/h），P2P 4 人每人上行 %.0f Mbps",
		len(calls), calls["c_1"].state, calls["c_1"].reason, calls["c_1"].by,
		calls["c_2"].state, calls["c_2"].reason,
		sfuIn, sfuOut, sfuIn+sfuOut, oneOut, sfuOut/oneOut, oneIn+oneOut, (sfuIn+sfuOut)/(oneIn+oneOut),
		costSFU, mcuOut, sfuIn+mcuOut, costMCU, p2p4)
}

// ---------- [5] 66.5 群聊：4 成员 3 消息手算三种扩散 ----------

func account5Group() string {
	members := []string{"u1", "u2", "u3", "u4"}
	n := len(members)
	msgs := [][2]int{{1, 2}, {2, 3}, {3, 1}} // {seq, 发送时在线人数}
	inbox := map[string]map[int]string{}
	for _, u := range members {
		inbox[u] = map[int]string{}
	}
	wCmds, hCmds, rCmds, wRecords := 0, 0, 0, 0
	for _, m := range msgs {
		seq, online := m[0], m[1]
		wCmds += 1 + n + online // 时间线 1 + 全成员收件箱 N + 在线投递
		hCmds += 1 + online     // 时间线 1 + 在线投递
		rCmds += 1              // 只写时间线 1 次
		wRecords += 1 + n       // 时间线 1 + N 条收件箱指针
		for _, u := range members {
			inbox[u][seq] = fmt.Sprintf("m%d", seq) // 同 seq 覆盖，重复扩散天然幂等
		}
	}
	before := len(inbox["u1"])
	inbox["u1"][2] = "m2-replay"
	after := len(inbox["u1"])

	const groups = 3
	wReads, rReads := n, n*groups
	nStar := 0.4 / (10 * 17e-6) // 0.4 / (m × c)，m=10 条/秒，c=17 µs
	return fmt.Sprintf("4 成员×3 消息：W=%d 条命令/%d 条记录、H=%d/%d、R=%d/%d；重放 m2 后 u1 收件箱 %d→%d 条（幂等）；上线补齐读放大 %dx（W %d 次 vs R %d 次）；N*=0.4/(10×17µs)≈%.0f→保守取 2000 人",
		wCmds, wRecords, hCmds, len(msgs), rCmds, len(msgs), before, after,
		rReads/wReads, wReads, rReads, nStar)
}

// ---------- [6] 66.6 流媒体：GOP 与 HLS 切片对齐 ----------

// cut：「第 i 片终点 = 第一个 >= i*target 的关键帧」，尾巴按 total 截断。
func cut(keys []float64, target, total float64) []float64 {
	var out []float64
	prev, i := 0.0, 1
	for seg := 1; i < len(keys); seg++ {
		for i < len(keys) && keys[i] < float64(seg)*target-1e-9 {
			i++
		}
		if i >= len(keys) {
			break
		}
		out = append(out, keys[i]-prev)
		prev, i = keys[i], i+1
	}
	if total-prev > 1e-9 {
		out = append(out, total-prev)
	}
	return out
}

func account6HLS() string {
	names := []string{"g1 2s GOP", "g2 1s GOP", "g3 1.5s GOP", "g4 抖动源"}
	keys := [][]float64{
		{0, 2, 4, 6, 8, 10},
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
		{0, 1.5, 3, 4.5, 6, 7.5, 9, 10.5},
		{0, 2, 2.7, 4.2, 5.96667, 7.96667, 8.13333, 9.86667, 11.0667},
	}
	parts := make([]string, 0, len(names))
	for idx, ks := range keys {
		d := cut(ks, 2, 12)
		mn, mx, mean := d[0], d[0], 0.0
		for _, v := range d {
			mean += v
			mn, mx = math.Min(mn, v), math.Max(mx, v)
		}
		mean /= float64(len(d))
		sd := 0.0
		for _, v := range d {
			sd += (v - mean) * (v - mean)
		}
		sd = math.Sqrt(sd / float64(len(d)))
		parts = append(parts, fmt.Sprintf("%s：%d 片 min=%.3f max=%.3f 均值=%.3f 标准差=%.3f TARGET=%.0f",
			names[idx], len(d), mn, mx, mean, sd, math.Ceil(mx)))
	}
	return strings.Join(parts, "；")
}

// ---------- 格式化小工具 ----------

func commas(n int) string {
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ",")
}
