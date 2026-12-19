// 69.6 设备生命周期与台账：原理版（纯 Go 标准库，无数据库、无网络）。
// 把一台设备从批量登记、激活、绑定、转责任人、退役、重新投用到报废、
// 数据保留期满清理走一遍，每一步都写进一条只追加的台账。
package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	telemetryRetentionDays = 180 // 退役后遥测原始数据保留 180 天
	ledgerRetentionYears   = 5   // 台账（合规证据）保留 5 年
)

type Device struct {
	Serial          string
	Model           string
	State           string // registered / activated / bound / retired / scrapped
	Owner           string
	Site            string
	ActivatedAt     string
	RetireAt        string
	DataPurgeAfter  string
	LedgerKeepUntil string
	PurgedRows      int64
}

type Event struct {
	Seq    int
	At     string
	Serial string
	Action string
	From   string
	To     string
	By     string
	Note   string
}

type Ledger struct{ events []Event }

func (l *Ledger) add(at, serial, action, from, to, by, note string) {
	l.events = append(l.events, Event{len(l.events) + 1, at, serial, action, from, to, by, note})
}

type Registry struct {
	devices        map[string]*Device
	ledger         Ledger
	activationReqs map[string]string // req_id -> serial（激活幂等）
}

func NewRegistry() *Registry {
	return &Registry{devices: map[string]*Device{}, activationReqs: map[string]string{}}
}

var serialRe = regexp.MustCompile(`^D-\d{4}$`)

// importBatch 批量导入：格式不合法拒绝、批内重复去重、已存在按幂等返回，不新建第二条。
func (r *Registry) importBatch(rows [][3]string, at, operator string) {
	created, dup, invalid := 0, 0, 0
	seen := map[string]bool{}
	for _, row := range rows {
		serial, model, note := row[0], row[1], row[2]
		_ = note
		if !serialRe.MatchString(serial) || strings.TrimSpace(model) == "" {
			invalid++
			fmt.Printf("  %s import %-10s 拒绝：序列号格式不合法（要 D-四位数字）或型号为空\n", at, serial)
			continue
		}
		if seen[serial] {
			dup++
			fmt.Printf("  %s import %-10s 跳过：批内重复\n", at, serial)
			continue
		}
		seen[serial] = true
		if d, ok := r.devices[serial]; ok {
			dup++
			fmt.Printf("  %s import %-10s 幂等返回已有设备（state=%s），不新建\n", at, serial, d.State)
			continue
		}
		r.devices[serial] = &Device{Serial: serial, Model: model, State: "registered"}
		r.ledger.add(at, serial, "import", "-", "registered", operator, "model="+model)
		created++
		fmt.Printf("  %s import %-10s 新建 → registered（model=%s）\n", at, serial, model)
	}
	fmt.Printf("  批量导入汇总：total=%d created=%d duplicate=%d invalid=%d\n", len(rows), created, dup, invalid)
}

func activationCode(serial string) string { return "AC-" + strings.TrimPrefix(serial, "D-") + "-9f2a" }

func (r *Registry) activate(serial, code, req, at, operator string) {
	d, ok := r.devices[serial]
	if !ok {
		fmt.Printf("  %s activate %s 拒绝：设备不存在\n", at, serial)
		return
	}
	if prev, ok := r.activationReqs[req]; ok {
		fmt.Printf("  %s activate %s 幂等：req=%s 已用于 %s，不重复写台账\n", at, serial, req, prev)
		return
	}
	if d.State != "registered" {
		fmt.Printf("  %s activate %s 拒绝：当前 state=%s，只有 registered 能激活\n", at, serial, d.State)
		return
	}
	if code != activationCode(serial) {
		fmt.Printf("  %s activate %s 拒绝：激活码错误\n", at, serial)
		return
	}
	d.State = "activated"
	d.ActivatedAt = at
	r.activationReqs[req] = serial
	r.ledger.add(at, serial, "activate", "registered", "activated", operator, "req="+req)
	fmt.Printf("  %s activate %s registered → activated（req=%s）\n", at, serial, req)
}

func (r *Registry) bind(serial, owner, site, at, operator string) {
	d, ok := r.devices[serial]
	if !ok {
		fmt.Printf("  %s bind %s 拒绝：设备不存在\n", at, serial)
		return
	}
	if d.State != "activated" && d.State != "retired" {
		fmt.Printf("  %s bind %s 拒绝：当前 state=%s，只有 activated / retired 能绑定（已绑定请用 transfer）\n", at, serial, d.State)
		return
	}
	from := d.State
	d.State = "bound"
	d.Owner, d.Site = owner, site
	d.RetireAt, d.DataPurgeAfter, d.LedgerKeepUntil = "", "", ""
	r.ledger.add(at, serial, "bind", from, "bound", operator, "owner="+owner+" site="+site)
	fmt.Printf("  %s bind %s %s → bound（责任人=%s，位置=%s）\n", at, serial, from, owner, site)
}

func (r *Registry) transfer(serial, newOwner, at, operator string) {
	d, ok := r.devices[serial]
	if !ok || d.State != "bound" {
		fmt.Printf("  %s transfer %s 拒绝：只有 bound 能转责任人\n", at, serial)
		return
	}
	old := d.Owner
	d.Owner = newOwner
	r.ledger.add(at, serial, "transfer", "bound", "bound", operator, "owner "+old+" -> "+newOwner)
	fmt.Printf("  %s transfer %s 责任人 %s → %s（state 仍为 bound）\n", at, serial, old, newOwner)
}

func addDays(at string, days int) string {
	t, err := time.Parse("2006-01-02", at)
	if err != nil {
		panic(err)
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

func addYears(at string, years int) string {
	t, err := time.Parse("2006-01-02", at)
	if err != nil {
		panic(err)
	}
	return t.AddDate(years, 0, 0).Format("2006-01-02")
}

func (r *Registry) retire(serial, reason, at, operator string) {
	d, ok := r.devices[serial]
	if !ok {
		return
	}
	if d.State != "bound" && d.State != "activated" {
		fmt.Printf("  %s retire %s 拒绝：当前 state=%s，不能退役\n", at, serial, d.State)
		return
	}
	from := d.State
	d.State = "retired"
	d.RetireAt = at
	d.DataPurgeAfter = addDays(at, telemetryRetentionDays)
	d.LedgerKeepUntil = addYears(at, ledgerRetentionYears)
	r.ledger.add(at, serial, "retire", from, "retired", operator, "reason="+reason)
	fmt.Printf("  %s retire %s %s → retired（原因=%s，遥测保留到 %s，台账保留到 %s）\n",
		at, serial, from, reason, d.DataPurgeAfter, d.LedgerKeepUntil)
}

func (r *Registry) scrap(serial, reason, at, operator string) {
	d, ok := r.devices[serial]
	if !ok {
		return
	}
	if d.State != "retired" && d.State != "registered" {
		fmt.Printf("  %s scrap %s 拒绝：当前 state=%s，只有 retired / registered 能报废\n", at, serial, d.State)
		return
	}
	from := d.State
	d.State = "scrapped"
	r.ledger.add(at, serial, "scrap", from, "scrapped", operator, "reason="+reason)
	fmt.Printf("  %s scrap %s %s → scrapped（终态，不可再激活 / 绑定）\n", at, serial, from)
}

func (r *Registry) purgeData(serial string, rows int64, at, operator string) {
	d, ok := r.devices[serial]
	if !ok {
		return
	}
	if d.State != "retired" && d.State != "scrapped" {
		fmt.Printf("  %s purge_data %s 拒绝：设备仍在用（state=%s），不能删数据\n", at, serial, d.State)
		return
	}
	if at < d.DataPurgeAfter {
		fmt.Printf("  %s purge_data %s 拒绝：遥测保留期到 %s 才满（当前 %s）\n", at, serial, d.DataPurgeAfter, at)
		return
	}
	d.PurgedRows = rows
	r.ledger.add(at, serial, "purge_data", d.State, d.State, operator,
		fmt.Sprintf("telemetry rows=%d purged; ledger kept until %s", rows, d.LedgerKeepUntil))
	fmt.Printf("  %s purge_data %s 清理遥测 %d 行（台账保留到 %s，不随遥测一起删）\n",
		at, serial, rows, d.LedgerKeepUntil)
}

func main() {
	r := NewRegistry()
	fmt.Println("[69.6] 设备生命周期与台账 · 原理版（纯 Go，固定日期输入）")
	fmt.Println("\n== 1) 批量导入 5 行（含批内重复与非法序列号）==")
	r.importBatch([][3]string{
		{"D-1001", "door-lock", "1号楼门禁"},
		{"D-1002", "temp-sensor", "4号楼温控"},
		{"D-1003", "temp-sensor", "4号楼温控"},
		{"D-1003", "temp-sensor", "批内重复"},
		{"bad-serial", "temp-sensor", "非法序列号"},
	}, "2026-01-10", "importer")

	fmt.Println("\n== 2) 激活：错码拒绝、重复请求幂等 ==")
	r.activate("D-1001", "AC-9999-0000", "act-wrong", "2026-02-01", "installer")
	r.activate("D-1001", activationCode("D-1001"), "act-1", "2026-02-01", "installer")
	r.activate("D-1001", activationCode("D-1001"), "act-1", "2026-02-01", "installer")
	r.activate("D-1002", activationCode("D-1002"), "act-2", "2026-02-02", "installer")

	fmt.Println("\n== 3) 绑定与转责任人 ==")
	r.bind("D-1001", "老周", "华东-3号楼", "2026-02-03", "ops-admin")
	r.bind("D-1001", "老周", "华东-3号楼", "2026-02-03", "ops-admin")
	r.bind("D-1002", "阿敏", "华东-4号楼", "2026-02-03", "ops-admin")
	r.transfer("D-1001", "小李", "2026-03-01", "ops-admin")

	fmt.Println("\n== 4) D-1001 退役 → 不能激活 → 重新投用（保留期取消）==")
	r.retire("D-1001", "门禁故障停用", "2026-06-01", "老周")
	r.activate("D-1001", activationCode("D-1001"), "act-again", "2026-06-05", "installer")
	r.bind("D-1001", "小张", "华北-1号楼", "2026-06-10", "ops-admin")

	fmt.Println("\n== 5) D-1002 退役 → 保留期内拒绝清数据 → 报废 → 期满清数据（台账保留）==")
	r.retire("D-1002", "设备老化", "2026-06-15", "阿敏")
	r.purgeData("D-1002", 1234567, "2026-07-01", "scheduler")
	r.scrap("D-1002", "报废回收", "2026-07-02", "阿敏")
	r.bind("D-1002", "任何人", "任何位置", "2026-07-03", "ops-admin")
	r.activate("D-1002", activationCode("D-1002"), "act-3", "2026-07-03", "installer")
	r.purgeData("D-1002", 1234567, "2026-12-13", "scheduler")

	fmt.Println("\n== 6) 最终状态 ==")
	serials := make([]string, 0, len(r.devices))
	for s := range r.devices {
		serials = append(serials, s)
	}
	sort.Strings(serials)
	for _, s := range serials {
		d := r.devices[s]
		extra := ""
		if d.Owner != "" {
			extra = fmt.Sprintf(" owner=%s site=%s", d.Owner, d.Site)
		}
		if d.PurgedRows > 0 {
			extra += fmt.Sprintf(" purged=%d", d.PurgedRows)
		}
		fmt.Printf("  %s state=%s%s\n", d.Serial, d.State, extra)
	}
	actions := map[string]int{}
	for _, e := range r.ledger.events {
		actions[e.Action]++
	}
	keys := make([]string, 0, len(actions))
	for k := range actions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, actions[k]))
	}
	fmt.Printf("  台账共 %d 条（只追加）：%s\n", len(r.ledger.events), strings.Join(parts, " "))

	fmt.Println("\n== 7) D-1002 台账（该设备全部生命周期证据）==")
	for _, e := range r.ledger.events {
		if e.Serial == "D-1002" {
			fmt.Printf("  #%02d %s %-9s %-10s %s -> %s [%s] %s\n", e.Seq, e.At, e.Serial, e.Action, e.From, e.To, e.By, e.Note)
		}
	}
}
