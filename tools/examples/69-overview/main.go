// 第 69 章 物联网 · 五笔账：把 69.0–69.5 每一节原理版的同一组输入搬进一个程序。
// 只用 Go 标准库：不读文件、不连 broker / 数据库、不取当前时间、不发网络请求。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

func main() {
	fmt.Println("第 69 章 物联网 · 五笔账（与 69.0–69.5 每节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1]  " + ledger1Access())
	fmt.Println("[2]  " + ledger2Shadow())
	fmt.Println("[3]  " + ledger3Messages())
	fmt.Println("[4]  " + ledger4Edge())
	fmt.Println("[5]  " + ledger5OTA())
	fmt.Println()
	fmt.Println("五行都来自同一套输入：从设备能不能连上、离线时命令算不算数，到消息放大、断网落盘与固件回滚，连成一条物联网业务链路。")
}

// ---------- [1] 69.0 / 69.1 接入：会话保留 + QoS 取小 + 保留消息 ----------

type session struct {
	id     string
	clean  bool // clean session=true：断开即销毁会话与离线队列
	subQoS int
	queue  []string
}

// matchFilter 按 MQTT 3.1.1 规则匹配主题：'+' 恰好一层，'#' 余下所有层且必须在最后。
func matchFilter(filter, topic string) bool {
	f := strings.Split(filter, "/")
	t := strings.Split(topic, "/")
	for i, seg := range f {
		if seg == "#" {
			return i == len(f)-1
		}
		if i >= len(t) {
			return false
		}
		if seg != "+" && seg != t[i] {
			return false
		}
	}
	return len(f) == len(t)
}

func ledger1Access() string {
	ss := []*session{
		{id: "gw-persist", subQoS: 1},            // 持久会话，订阅 QoS 1
		{id: "gw-clean", clean: true, subQoS: 1}, // clean session=true
		{id: "gw-q0", subQoS: 0},                 // 持久会话，但订阅 QoS 0
	}
	retained := map[string]string{}
	send := func(topic, payload string, pubQoS int, retain bool) {
		if retain {
			retained[topic] = payload // 保留消息只留最后一条
		}
		for _, s := range ss {
			if !matchFilter("dev/+/cmd", topic) && !matchFilter("dev/+/state", topic) {
				continue
			}
			q := pubQoS
			if s.subQoS < q {
				q = s.subQoS // QoS 取小：min(发布, 订阅)
			}
			if s.clean || q == 0 { // 不保留会话，或取小后是 QoS 0，都不进离线队列
				continue
			}
			s.queue = append(s.queue, payload)
		}
	}
	send("dev/1001/cmd", "cmd-a", 1, false)
	send("dev/1001/cmd", "cmd-b", 1, false)
	send("dev/3003/state", "on", 0, true)

	// 重连后：持久会话补发离线队列，三台设备都能读到 retained。
	got := map[string]int{}
	for _, s := range ss {
		got[s.id] = len(s.queue)
		if _, ok := retained["dev/3003/state"]; ok {
			got[s.id]++ // 保留消息在重连订阅时下发一条
		}
	}
	// QoS 取小：一条 qos2 发布，三个订阅者按自己的订阅等级拿到取小后的档位。
	qosOut := make([]string, 0, 3)
	for _, sub := range []int{0, 1, 2} {
		q := 2
		if sub < q {
			q = sub
		}
		qosOut = append(qosOut, fmt.Sprintf("qos%d", q))
	}
	return fmt.Sprintf("接入：离线 2 条 qos1 命令 + 1 条 qos0 保留 → 重连后 gw-persist 补发 2 + 保留 1（共 %d 条）、gw-clean 0 + 保留 1（共 %d 条）、gw-q0 0 + 保留 1（共 %d 条）；qos2 发布遇订阅 0/1/2 → 取小 %s",
		got["gw-persist"], got["gw-clean"], got["gw-q0"], strings.Join(qosOut, "/"))
}

// ---------- [2] 69.2 设备影子：desired / reported / delta / version CAS ----------

type shadow struct {
	desired  map[string]any
	reported map[string]any
	version  int64
}

func (s *shadow) applyDesired(patch map[string]any, expectedVersion int64) (int64, string) {
	if expectedVersion != 0 && expectedVersion != s.version {
		return s.version, fmt.Sprintf("版本冲突：期望 %d，实际 %d", expectedVersion, s.version)
	}
	for k, v := range patch {
		s.desired[k] = v
	}
	s.version++
	return s.version, ""
}

func (s *shadow) report(patch map[string]any) {
	for k, v := range patch {
		s.reported[k] = v
	}
	s.version++
}

func (s *shadow) delta() string {
	var out []string
	for _, k := range sortedKeys(s.desired) {
		if v, ok := s.reported[k]; !ok || v != s.desired[k] {
			out = append(out, fmt.Sprintf("%s=%v", k, s.desired[k]))
		}
	}
	if len(out) == 0 {
		return "空"
	}
	return strings.Join(out, ",")
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func ledger2Shadow() string {
	s := &shadow{desired: map[string]any{}, reported: map[string]any{}}
	v1, _ := s.applyDesired(map[string]any{"power": true, "target_temp": 26.0}, 0)
	d1 := s.delta()
	s.report(map[string]any{"power": true, "current_temp": 23.5})
	d2 := s.delta()
	_, errMsg := s.applyDesired(map[string]any{"target_temp": 28.0}, 1) // 拿旧 version 写入
	return fmt.Sprintf("影子：写 desired(power=true,target_temp=26) → version=%d delta=[%s]；设备上报 power=true,current_temp=23.5 → delta=[%s]；拿旧 version=1 再写 → %s",
		v1, d1, d2, errMsg)
}

// ---------- [3] 69.3 海量连接与消息：容量、放大与合并 ----------

func ledger3Messages() string {
	const (
		devices    = 1_000_000
		periodSec  = 30
		connBytes  = 886     // 裸连接实测 886.4–887.0 B/连接
		deliverCap = 200_000 // 投递预算 20 万条/秒
		perSec     = devices / periodSec
	)
	perDay := int64(perSec) * 86400
	connMB := float64(devices*connBytes) / 1e6
	connMiB := float64(devices*connBytes) / (1024 * 1024)
	perMin := deliverCap * 60 / devices // 全量群控每分钟最多几次
	// 上行合并：100 台设备 × 10 条 50B JSON，逐条 54,000 B → 1s 窗口 1 条 18,464 B
	rawBytes, batchBytes := 54000, 18464
	batchPct := float64(batchBytes) * 100 / float64(rawBytes)
	savedPct := 100 - batchPct
	return fmt.Sprintf("消息：100 万设备 %ds 上报=%d 条/s（%.1f 亿点/天）；裸连接 %d B×100 万=%.0f MB（%.1f MiB，不含 TLS 与会话）；全量群控 1,000,000 条投递，按 20 万条/s 预算每分钟最多 %d 次；fan-out 50：2,000 条入站→100,000 条投递（50×，405ms）；上行合并 1,000 条 %d B→1 条 %d B（%.1f%%，省 %.1f%%）；共享订阅 8 条命令→网关 4/4",
		periodSec, perSec, float64(perDay)/1e8, connBytes, connMB, connMiB, perMin, rawBytes, batchBytes, batchPct, savedPct)
}

// ---------- [4] 69.4 边缘计算与断网续传：fsync 差距、组提交与 3 天容量账 ----------

func ledger4Edge() string {
	const (
		fsyncMs       = 21.2 // 实测中位数 21.2 ms/条
		pageCacheUs   = 26.0 // 无 fsync 实测中位数 26.0 µs/条
		batchN        = 1000
		devicesEdge   = 5000
		reportSec     = 10
		walPer1000    = 318893 // 原理版 WAL 实测：1000 条 200B 载荷=318,893 B
		sqlitePer1000 = 274432 // 生产版 SQLite 实测：1000 条=274,432 B
		days          = 3
	)
	ratio := fsyncMs * 1000 / pageCacheUs
	perRowMs := fsyncMs + float64(batchN)*pageCacheUs/1000
	batchPerSec := float64(batchN) / (perRowMs / 1000)
	rate := float64(devicesEdge) / reportSec // 500 条/秒
	seconds := float64(days * 24 * 3600)
	walGB := rate * (float64(walPer1000) / 1000) * seconds / 1e9
	sqliteGB := rate * (float64(sqlitePer1000) / 1000) * seconds / 1e9
	saving := (1 - sqliteGB/walGB) * 100
	return fmt.Sprintf("断网续传：fsync %.1f ms/条 vs 页缓存 %.1f µs/条 → %.0f×（逐条约 %.0f 条/s）；%d 条组提交 %.1f ms + %d×%.1f µs = %.1f ms → 约 %.0f 条/s；断网 %d 天：%.0f 条/s × WAL 约 %.0f B/条 × %.0f s = %.1f GB（SQLite 约 %.0f B/条 → %.1f GB，省 %.1f%%）",
		fsyncMs, pageCacheUs, ratio, 1000/fsyncMs, batchN, fsyncMs, batchN, pageCacheUs, perRowMs, batchPerSec,
		days, rate, float64(walPer1000)/1000, seconds, walGB, float64(sqlitePer1000)/1000, sqliteGB, saving)
}

// ---------- [5] 69.5 固件升级 OTA：下载时长、批次与 A/B 回滚 ----------

func firmware(n int) []byte {
	b := make([]byte, n)
	x := uint32(0x9e3779b9)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type abState struct {
	active, pending string
	attempts        int
	version, prev   string
}

func (s *abState) stage(slot, ver string) {
	s.pending, s.attempts, s.prev, s.version = slot, 0, s.version, ver
}

func (s *abState) bootFail(max int) string {
	s.attempts++
	if s.attempts >= max {
		s.pending, s.attempts, s.version = "", 0, s.prev
		return "回滚"
	}
	return "继续待启动"
}

func (s *abState) bootOK() { s.active, s.pending, s.attempts = s.pending, "", 0 }

func ledger5OTA() string {
	const fwMB, kbitTotal = 30, 30 * 8 * 1000 // 30 MB = 240,000 kbit
	nb100 := float64(kbitTotal) / 100         // 100 kbps → 2400 s
	nb10 := float64(kbitTotal) / 10           // 10 kbps → 24,000 s
	fw := firmware(4096)
	tampered := append([]byte(nil), fw...)
	tampered[100] ^= 0xff
	orig, bad := sha(fw)[:8], sha(tampered)[:8]
	st := abState{active: "A", version: "2.2.9"}
	st.stage("B", "2.3.0")
	st.bootFail(2)
	st.bootFail(2) // 第 2 次失败 → 回滚
	rollback := fmt.Sprintf("active=%s version=%s", st.active, st.version)
	st.stage("B", "2.3.0")
	st.bootOK()
	return fmt.Sprintf("OTA：%d MB=%d kbit，NB-IoT 100 kbps→%.0f s(%.1f min)、10 kbps→%.0f s(%.2f h)；首批 1 万×1%%=%d 台、100 万×0.1%%=%d 台；A/B 试启动失败 2 次 → %s，再升级成功 active=%s version=%s；改 1 字节 SHA256 %s→%s 不一致=%v",
		fwMB, kbitTotal, nb100, nb100/60, nb10, nb10/3600, 100, 1000, rollback, st.active, st.version, orig, bad, orig == bad)
}
