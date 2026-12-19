// 原理版（租户生命周期与开通）：纯 Go 标准库状态机，不连数据库
// 跑法：go run ./principle
package main

import (
	"fmt"
	"time"
)

func day(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

type Tenant struct {
	ID              string
	Name            string
	RequestID       string
	State           string
	PrevState       string
	TrialEnd        time.Time
	GraceEnd        time.Time
	ClosingEnd      time.Time
	ClosedAt        time.Time
	ExportDelivered bool
	ExportRows      int
	Resources       []string // 开通时建出来的资源，补偿时要按逆序删掉
	KeptInvoices    int      // 注销后按法定期限保留的发票数
}

var stateOrder = map[string]string{
	"requested→approved":               "审核通过",
	"requested→rejected":               "审核拒绝",
	"approved→provisioning":            "开始开通",
	"provisioning→trial":               "开通完成",
	"provisioning→provisioning_failed": "开通失败已补偿",
	"provisioning_failed→provisioning": "失败重试",
	"trial→active":                     "试用转付费",
	"trial→suspended":                  "试用到期未付费",
	"trial→closing":                    "试用期申请注销",
	"active→grace":                     "账单逾期进入宽限",
	"active→closing":                   "申请注销",
	"grace→active":                     "宽限期内补缴",
	"grace→suspended":                  "宽限期满停服",
	"grace→closing":                    "宽限期申请注销",
	"suspended→active":                 "续费结清恢复",
	"suspended→closing":                "申请注销",
	"closing→active":                   "冷静期内撤回注销",
	"closing→closed":                   "冷静期满并完成导出交接",
	"closed→purged":                    "保留期满彻底删除",
}

type Lifecycle struct {
	tenants map[string]*Tenant
	byReq   map[string]string
	seq     int
}

func newLifecycle() *Lifecycle {
	return &Lifecycle{tenants: map[string]*Tenant{}, byReq: map[string]string{}}
}

func (l *Lifecycle) move(t *Tenant, to string, at time.Time) {
	from := t.State
	key := from + "→" + to
	if _, ok := stateOrder[key]; !ok {
		fmt.Printf("  %s %s 迁移被拒：%s → %s 不在允许表里\n", at.Format("2006-01-02"), t.ID, from, to)
		return
	}
	t.State = to
	fmt.Printf("  %s %s %s → %s（%s）\n", at.Format("2006-01-02"), t.ID, from, to, stateOrder[key])
}

// apply 幂等：同一个 request_id 重复提交返回同一个租户，不会开出两家
func (l *Lifecycle) apply(req, name string, at time.Time) *Tenant {
	if id, ok := l.byReq[req]; ok {
		t := l.tenants[id]
		fmt.Printf("  %s 重复申请 %s → 返回已有租户 %s（state=%s），不新建\n", at.Format("2006-01-02"), req, t.ID, t.State)
		return t
	}
	l.seq++
	t := &Tenant{ID: fmt.Sprintf("t-%03d", l.seq), Name: name, RequestID: req, State: "requested"}
	l.tenants[t.ID] = t
	l.byReq[req] = t.ID
	fmt.Printf("  %s %s 提交申请 %s（%s）→ requested\n", at.Format("2006-01-02"), t.ID, req, name)
	return t
}

// provision 按步骤开通；failStep > 0 时在第 failStep 步注入失败，已建资源逆序补偿
func (l *Lifecycle) provision(t *Tenant, failStep int, at time.Time) bool {
	steps := []string{"创建租户元数据", "初始化默认配置", "创建首位管理员", "写入试用配额"}
	if t.State == "approved" {
		l.move(t, "provisioning", at)
	} else if t.State == "provisioning_failed" {
		l.move(t, "provisioning", at)
	} else {
		fmt.Printf("  %s %s 开通被拒：当前 state=%s，只有 approved / provisioning_failed 能开通\n",
			at.Format("2006-01-02"), t.ID, t.State)
		return false
	}
	for i, s := range steps {
		if failStep == i+1 {
			fmt.Printf("  %s %s 开通第 %d 步「%s」失败 → 逆序补偿\n", at.Format("2006-01-02"), t.ID, i+1, s)
			for j := len(t.Resources) - 1; j >= 0; j-- {
				fmt.Printf("      补偿：删除 %s\n", t.Resources[j])
			}
			t.Resources = nil
			l.move(t, "provisioning_failed", at)
			return false
		}
		t.Resources = append(t.Resources, s)
	}
	l.move(t, "trial", at)
	t.TrialEnd = at.AddDate(0, 0, 14)
	fmt.Printf("      试用期到 %s（14 天）\n", t.TrialEnd.Format("2006-01-02"))
	return true
}

func (l *Lifecycle) mustState(t *Tenant, want string, at time.Time, action string) bool {
	if t.State != want {
		fmt.Printf("  %s %s 动作「%s」被拒：当前 state=%s，需要 %s\n", at.Format("2006-01-02"), t.ID, action, t.State, want)
		return false
	}
	return true
}

func (l *Lifecycle) closeConfirmed(t *Tenant, at time.Time) {
	if t.State != "closing" {
		fmt.Printf("  %s %s 关闭被拒：当前 state=%s\n", at.Format("2006-01-02"), t.ID, t.State)
		return
	}
	if at.Before(t.ClosingEnd) {
		fmt.Printf("  %s %s 关闭被拒：冷静期到 %s 才满\n", at.Format("2006-01-02"), t.ID, t.ClosingEnd.Format("2006-01-02"))
		return
	}
	if !t.ExportDelivered {
		fmt.Printf("  %s %s 关闭被拒：导出交接还没完成（没有交接回执）\n", at.Format("2006-01-02"), t.ID)
		return
	}
	l.move(t, "closed", at)
	t.ClosedAt = at
	t.KeptInvoices = 5
	t.Resources = nil // 业务数据按 65.2 删除或销毁密钥；账务凭证按法定期限保留
	fmt.Printf("      主库业务数据已删除（或密钥销毁）；发票 %d 张按法定期限保留到 %s\n",
		t.KeptInvoices, at.AddDate(5, 0, 0).Format("2006-01-02"))
}

func (l *Lifecycle) purge(t *Tenant, at time.Time) {
	if t.State != "closed" {
		fmt.Printf("  %s %s 彻底删除被拒：当前 state=%s，只有 closed 能删除\n", at.Format("2006-01-02"), t.ID, t.State)
		return
	}
	due := t.ClosedAt.AddDate(5, 0, 0)
	if at.Before(due) {
		fmt.Printf("  %s %s 彻底删除被拒：账务凭证保留期到 %s\n", at.Format("2006-01-02"), t.ID, due.Format("2006-01-02"))
		return
	}
	l.move(t, "purged", at)
	t.KeptInvoices = 0
}

func main() {
	l := newLifecycle()
	fmt.Println("== 甲租户 t-001：申请 → 审核 → 开通失败补偿 → 重试 → 试用 → 转付费 ==")
	a := l.apply("req-001", "甲公司", day(2026, 1, 1))
	l.apply("req-001", "甲公司", day(2026, 1, 1)) // 重复提交
	l.move(a, "approved", day(2026, 1, 2))
	l.provision(a, 3, day(2026, 1, 3)) // 第 3 步注入失败
	l.provision(a, 0, day(2026, 1, 4)) // 重试成功
	l.move(a, "active", day(2026, 1, 10))
	l.move(a, "grace", day(2026, 3, 1))
	a.GraceEnd = day(2026, 3, 8)
	l.move(a, "active", day(2026, 3, 3))

	fmt.Println("\n== 乙租户 t-002：试用到期未付费 → 停服（保留数据）→ 续费恢复 ==")
	b := l.apply("req-002", "乙公司", day(2026, 1, 5))
	l.move(b, "approved", day(2026, 1, 6))
	l.provision(b, 0, day(2026, 1, 7))
	b.TrialEnd = day(2026, 1, 21)
	l.move(b, "suspended", day(2026, 1, 22)) // 试用到期未付费
	l.move(b, "active", day(2026, 1, 25))    // 补缴后恢复

	fmt.Println("\n== 乙租户注销：冷静期、导出交接、不可逆 ==")
	l.move(b, "closing", day(2026, 2, 1))
	b.ClosingEnd = day(2026, 3, 3)
	l.closeConfirmed(b, day(2026, 2, 15)) // 冷静期未满
	l.move(b, "active", day(2026, 2, 10)) // 冷静期内撤回
	l.move(b, "closing", day(2026, 2, 20))
	b.ClosingEnd = day(2026, 3, 22)
	l.closeConfirmed(b, day(2026, 3, 23)) // 冷静期满但未交接导出
	b.ExportDelivered = true
	b.ExportRows = 12347
	fmt.Printf("  %s %s 导出交接完成：12347 行，清单 + SHA-256 校验和已签收\n", day(2026, 3, 24).Format("2006-01-02"), b.ID)
	l.closeConfirmed(b, day(2026, 3, 24))
	l.move(b, "active", day(2026, 3, 25)) // 已 closed，不能恢复
	l.purge(b, day(2026, 3, 25))          // 保留期未满
	l.purge(b, day(2031, 3, 25))
	fmt.Println("\n== 最终状态 ==")
	for _, t := range []*Tenant{a, b} {
		fmt.Printf("  %s %s state=%s 资源=%d 保留发票=%d\n", t.ID, t.Name, t.State, len(t.Resources), t.KeptInvoices)
	}
}
