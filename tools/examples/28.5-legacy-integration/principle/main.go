package main

import (
	"errors"
	"fmt"
)

// 旧系统返回的原始模型：字段名和枚举都是历史包袱。
type legacyCustomer struct {
	CUST_NO  string `json:"CUST_NO"`
	STAT     int    `json:"STAT"`     // 0=正常 1=冻结 9=注销（无文档）
	AMT_UNIT int    `json:"AMT_UNIT"` // 1=元 2=分
	AMT      int64  `json:"AMT"`
}

type customer struct {
	ID          string
	Frozen      bool
	AmountCents int64
}

// 防腐层：只翻译字段含义，不写业务规则。
func acl(old legacyCustomer) (customer, error) {
	c := customer{ID: old.CUST_NO}
	switch old.STAT {
	case 0:
	case 1:
		c.Frozen = true
	case 9:
		return customer{}, errors.New("ERR_LEGACY_9: 已注销")
	default:
		return customer{}, fmt.Errorf("ERR_LEGACY_STAT_%d: 未知状态", old.STAT)
	}
	switch old.AMT_UNIT {
	case 1:
		c.AmountCents = old.AMT * 100 // 元 → 分
	case 2:
		c.AmountCents = old.AMT // 本来就是分
	default:
		return customer{}, fmt.Errorf("ERR_LEGACY_UNIT_%d: 未知单位", old.AMT_UNIT)
	}
	return c, nil
}

// 直读旧表的写法：AMT 一律当元，AMT_UNIT 被忽略。
func naive(old legacyCustomer) customer {
	return customer{ID: old.CUST_NO, Frozen: old.STAT == 1, AmountCents: old.AMT * 100}
}

func main() {
	rows := []legacyCustomer{
		{CUST_NO: "c-1001", STAT: 0, AMT_UNIT: 1, AMT: 800},
		{CUST_NO: "c-1002", STAT: 1, AMT_UNIT: 2, AMT: 12345},
		{CUST_NO: "c-1003", STAT: 9, AMT_UNIT: 1, AMT: 50},
	}
	mismatch := 0
	for _, old := range rows {
		want, err := acl(old)
		got := naive(old)
		if err != nil {
			fmt.Printf("ACL %s 拒绝: %v | 直读旧表却返回 %+v\n", old.CUST_NO, err, got)
			mismatch++
			continue
		}
		mark := "一致"
		if want != got {
			mark = "不一致"
			mismatch++
		}
		fmt.Printf("ACL %s -> %+v | 直读旧表 -> %+v | %s\n", old.CUST_NO, want, got, mark)
	}
	fmt.Printf("手算对账: 比较 %d 条, 不一致 %d 条\n", len(rows), mismatch)
	for i, route := range []string{"old", "new", "old"} {
		fmt.Printf("路由第 %d 次: route=%s 实际服务=%s\n", i+1, route, route)
	}
}
