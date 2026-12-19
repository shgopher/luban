// 74.8 投放平台与广告主控制台 · 原理版：纯 Go 标准库。
// 演示：四级对象（广告主→计划→单元→创意）、预算层级约束、出价批量操作与幂等、
// 乐观锁版本冲突、角色 / 代理商权限、预算变更审批流、变更回滚。
package main

import (
	"fmt"
	"sort"
)

type account struct {
	id          string
	dailyBudget int // 分
}
type campaign struct {
	id, accountID string
	dailyBudget   int
	version       int
	status        string
}
type adGroup struct {
	id, campaignID string
	dailyBudget    int
	bid, maxBid    int // 分
	version        int
	status         string
}
type changeLog struct {
	id       int
	entity   string
	key      string
	batch    string
	oldVal   int
	newVal   int
	actor    string
	reverted bool
}

var (
	accounts = map[string]*account{"A1": {"A1", 10000000}} // 10 万元
	camps    = map[string]*campaign{
		"camp1": {"camp1", "A1", 5000000, 1, "running"},
		"camp2": {"camp2", "A1", 4000000, 1, "running"},
	}
	groups = map[string]*adGroup{
		"g1": {"g1", "camp1", 3000000, 200, 500, 1, "running"},
		"g2": {"g2", "camp1", 1500000, 300, 500, 1, "running"},
		"g3": {"g3", "camp2", 4000000, 480, 500, 1, "running"},
	}
	roles   = map[string]string{"owner_u": "owner", "op_u": "operator", "viewer_v": "viewer", "agency_x": "agency"}
	binding = map[string]map[string]bool{"agency_x": {"A2": true}} // 代理商只绑定了 A2
	logs    []changeLog
	batches = map[string]bool{} // batch_id + group 的幂等键
	reqs    = []budgetReq{}
)

type budgetReq struct {
	id, campID string
	oldBudget  int
	newBudget  int
	requester  string
	state      string
}

func canWrite(user, advertiser string) error {
	role, ok := roles[user]
	if !ok {
		return fmt.Errorf("未知操作人 %s", user)
	}
	switch role {
	case "owner", "operator":
		return nil
	case "viewer", "finance":
		return fmt.Errorf("只读角色不能修改，操作人=%s 角色=%s", user, role)
	case "agency":
		if binding[user][advertiser] {
			return nil
		}
		return fmt.Errorf("代理商 %s 未绑定广告主 %s，无权操作", user, advertiser)
	}
	return fmt.Errorf("不支持的账号类型")
}

func groupAdvertiser(g *adGroup) string {
	return camps[g.campaignID].accountID
}

func addCampaign(id, acc string, budget int) (*campaign, error) {
	sum := budget
	for _, c := range camps {
		if c.accountID == acc && c.status == "running" {
			sum += c.dailyBudget
		}
	}
	if sum > accounts[acc].dailyBudget {
		return nil, fmt.Errorf("计划日预算之和 %d 分超过账户日预算 %d 分（新增 %d）", sum, accounts[acc].dailyBudget, budget)
	}
	c := &campaign{id, acc, budget, 1, "running"}
	camps[id] = c
	return c, nil
}

func updateBid(user, gid string, newBid, expectedVer int, batch string) (string, error) {
	g := groups[gid]
	if err := canWrite(user, groupAdvertiser(g)); err != nil {
		return "", err
	}
	if newBid > g.maxBid {
		return "", fmt.Errorf("%s 出价 %d 分超过上限 %d 分", gid, newBid, g.maxBid)
	}
	if batch != "" {
		key := batch + "|" + gid
		if batches[key] {
			return "duplicate_skipped", nil
		}
	}
	if expectedVer != g.version {
		return "", fmt.Errorf("%s 版本冲突: 期望 v%d，当前 v%d", gid, expectedVer, g.version)
	}
	old := g.bid
	g.bid = newBid
	g.version++
	logs = append(logs, changeLog{len(logs) + 1, "ad_group", gid, batch, old, newBid, user, false})
	if batch != "" {
		batches[batch+"|"+gid] = true
	}
	return fmt.Sprintf("ok v%d bid=%d", g.version, g.bid), nil
}

func batchRaiseBid(user, batch string, ids []string, pct int) {
	for _, gid := range ids {
		g := groups[gid]
		newBid := g.bid * (100 + pct) / 100
		res, err := updateBid(user, gid, newBid, g.version, batch)
		if err != nil {
			fmt.Printf("  %s → %d 分: 失败 %v\n", gid, newBid, err)
		} else {
			fmt.Printf("  %s → %d 分: %s\n", gid, newBid, res)
		}
	}
}

func requestBudget(user, cid string, newBudget int) {
	c := camps[cid]
	if err := canWrite(user, c.accountID); err != nil {
		fmt.Printf("  申请被拒: %v\n", err)
		return
	}
	pct := (newBudget - c.dailyBudget) * 100 / c.dailyBudget
	if pct <= 20 {
		c.dailyBudget = newBudget
		c.version++
		logs = append(logs, changeLog{len(logs) + 1, "campaign", cid, "", 0, newBudget, user, false})
		fmt.Printf("  预算变更 %s → %d 分（%+d%% ≤ 20%%）: 自动生效\n", cid, newBudget, pct)
		return
	}
	r := budgetReq{fmt.Sprintf("REQ-%d", len(reqs)+1), cid, c.dailyBudget, newBudget, user, "pending"}
	reqs = append(reqs, r)
	fmt.Printf("  预算变更 %s → %d 分（%+d%% > 20%%）: 生成审批单 %s state=pending\n", cid, newBudget, pct, r.id)
}

func decideBudget(user, id string, approve bool) {
	if roles[user] != "owner" {
		fmt.Printf("  审批 %s 被拒: 只有 owner 可以审批（%s 是 %s）\n", id, user, roles[user])
		return
	}
	for i := range reqs {
		if reqs[i].id != id || reqs[i].state != "pending" {
			continue
		}
		if !approve {
			reqs[i].state = "rejected"
			fmt.Printf("  审批 %s: rejected，预算保持 %d 分\n", id, camps[reqs[i].campID].dailyBudget)
			return
		}
		c := camps[reqs[i].campID]
		// 重算层级约束
		sum := reqs[i].newBudget
		for _, o := range camps {
			if o.id != c.id && o.accountID == c.accountID && o.status == "running" {
				sum += o.dailyBudget
			}
		}
		if sum > accounts[c.accountID].dailyBudget {
			fmt.Printf("  审批 %s 被拒: 计划预算之和 %d 超过账户日预算 %d\n", id, sum, accounts[c.accountID].dailyBudget)
			return
		}
		c.dailyBudget = reqs[i].newBudget
		c.version++
		reqs[i].state = "approved"
		logs = append(logs, changeLog{len(logs) + 1, "campaign", c.id, "", reqs[i].oldBudget, reqs[i].newBudget, user, false})
		fmt.Printf("  审批 %s: approved → %s 日预算 %d 分\n", id, c.id, c.dailyBudget)
		return
	}
}

func revertChange(user string, logID int) {
	if err := canWrite(user, accounts["A1"].id); err != nil {
		fmt.Printf("  回滚#%d 被拒: %v\n", logID, err)
		return
	}
	for i := range logs {
		l := &logs[i]
		if l.id != logID || l.entity != "ad_group" {
			continue
		}
		if l.reverted {
			fmt.Printf("  回滚#%d 被拒: 已经回滚过\n", logID)
			return
		}
		g := groups[l.key]
		g.bid = l.oldVal
		g.version++
		l.reverted = true
		fmt.Printf("  回滚#%d: %s bid 恢复为 %d 分，版本 v%d\n", logID, g.id, g.bid, g.version)
		return
	}
}

func main() {
	fmt.Println("=== 74.8 投放控制台：层级、权限、批量与审批 ===")
	fmt.Printf("初始: A1 日预算 %d 分；camp1 %d + camp2 %d = %d 分\n",
		accounts["A1"].dailyBudget, camps["camp1"].dailyBudget, camps["camp2"].dailyBudget,
		camps["camp1"].dailyBudget+camps["camp2"].dailyBudget)

	fmt.Println("\n1. 新建计划 camp3 预算 2000000 分（账户剩 1000000）")
	if _, err := addCampaign("camp3", "A1", 2000000); err != nil {
		fmt.Println("  被拒:", err)
	}

	fmt.Println("\n2. 批量提价 10%：批次 B-9001，g1/g2/g3 各提 10%（g3 480→528 超过上限 500）")
	batchRaiseBid("op_u", "B-9001", []string{"g1", "g2", "g3"}, 10)
	fmt.Println("  同一批次 B-9001 重放一次（幂等）:")
	batchRaiseBid("op_u", "B-9001", []string{"g1", "g2", "g3"}, 10)

	fmt.Println("\n3. 乐观锁版本冲突：两位运营都基于 v2 把 g1 改成 250 分")
	if res, err := updateBid("op_u", "g1", 250, 2, ""); err != nil {
		fmt.Println("  第一位被拒:", err)
	} else {
		fmt.Println("  第一位:", res)
	}
	if res, err := updateBid("owner_u", "g1", 240, 2, ""); err != nil {
		fmt.Println("  第二位被拒:", err)
	} else {
		fmt.Println("  第二位:", res)
	}

	fmt.Println("\n4. 权限：agency_x 未绑定 A1；viewer_v 只读")
	if res, err := updateBid("agency_x", "g2", 320, 2, ""); err != nil {
		fmt.Println("  代理商被拒:", err)
	} else {
		fmt.Println("  代理商:", res)
	}
	if res, err := updateBid("viewer_v", "g2", 320, 2, ""); err != nil {
		fmt.Println("  只读被拒:", err)
	} else {
		fmt.Println("  只读:", res)
	}

	fmt.Println("\n5. 预算变更审批：camp2 4000000 → 5000000（+25%，超 20% 要审批）")
	requestBudget("op_u", "camp2", 5000000)
	decideBudget("op_u", "REQ-1", true)
	decideBudget("owner_u", "REQ-1", true)
	fmt.Println("  再提一单 camp2 → 6200000（+24%），owner 驳回:")
	requestBudget("op_u", "camp2", 6200000)
	decideBudget("owner_u", "REQ-2", false)

	fmt.Println("\n6. 回滚：撤销批次 B-9001 对 g1 的提价（变更记录 #1）")
	revertChange("owner_u", 1)
	revertChange("owner_u", 1)

	fmt.Println("\n=== 最终状态 ===")
	var ids []string
	for id := range camps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := camps[id]
		fmt.Printf("  %s 日预算=%d 分 v%d %s\n", c.id, c.dailyBudget, c.version, c.status)
	}
	ids = ids[:0]
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		g := groups[id]
		fmt.Printf("  %s bid=%d 分 max=%d v%d\n", g.id, g.bid, g.maxBid, g.version)
	}
	for _, r := range reqs {
		fmt.Printf("  %s %s %d→%d 分 state=%s\n", r.id, r.campID, r.oldBudget, r.newBudget, r.state)
	}
	fmt.Printf("  变更记录 %d 条，其中已回滚 1 条\n", len(logs))
}
