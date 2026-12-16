package main

import "fmt"

type record struct {
	id        int
	kind      string
	ageDays   int
	legalHold bool
}

// 保留期下限，单位天；一年按 365 天算，闰日不参与判定。
var minRetention = map[string]int{
	"payment_txn":    10 * 365, // 2026-01-01 起：交易记录至少保存 10 年
	"medical_record": 30 * 365, // 住院病历至少保存 30 年
	"order":          3 * 365,  // 电商交易信息至少保存 3 年
}

func canDelete(r record) bool {
	if r.legalHold {
		return false // 法务冻结优先于任何到期判断
	}
	keep, ok := minRetention[r.kind]
	if !ok {
		return true // 未分类数据走通用策略，此处从简
	}
	return r.ageDays >= keep
}

func main() {
	rows := []record{
		{1, "order", 1461, false},
		{2, "order", 365, false},
		{3, "payment_txn", 3287, false},
		{4, "medical_record", 11323, true},
		{5, "medical_record", 11323, false},
	}
	fmt.Println("id kind           legal_hold age_days keep_days can_delete")
	for _, r := range rows {
		fmt.Printf("%-2d %-15s %-10t %-8d %-9d %t\n",
			r.id, r.kind, r.legalHold, r.ageDays, minRetention[r.kind], canDelete(r))
	}
	for _, r := range rows {
		if !canDelete(r) {
			fmt.Printf("DENY id=%d kind=%s keep_days=%d age_days=%d legal_hold=%t\n",
				r.id, r.kind, minRetention[r.kind], r.ageDays, r.legalHold)
		}
	}
}
