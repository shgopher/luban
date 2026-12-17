package main

import (
	"fmt"
	"strings"
)

// 层级序号：数字越小越靠上游；APP 是终端，只能被消费。
var rank = map[string]int{"ODS": 0, "DWD": 1, "DWS": 2, "ADS": 3, "APP": 4}

type dataset struct {
	name, layer, owner, class string
	sla, keep                 int
} // sla/keep 为 0 视为缺
type pipeline struct {
	name, owner, out string
	in               []string
}

// 一份手工登记的数据集清单；生产版从 PostgreSQL 读同样字段。
var datasets = []dataset{
	{"ods_payments", "ODS", "pay-eng", "L4", 0, 0}, // 缺 SLA、留存期
	{"dwd_trade_order_di", "DWD", "dw-trade", "L3", 15, 1095},
	{"dwd_user_profile", "DWD", "dw-user", "L3", 60, 1095},
	{"dws_trade_sales_1d", "DWS", "dw-trade", "L2", 30, 1095},
	{"dws_user_value_1d", "DWS", "", "L3", 60, 730}, // 缺 owner
	{"ads_finance_report", "ADS", "fin-team", "L3", 120, 1825},
	{"ml_churn_feature", "APP", "ml-team", "L3", 60, 365},
}

var pipelines = []pipeline{
	{"finance_report", "fin-team", "ads_finance_report", []string{"ods_payments"}},                     // 越层
	{"sales_daily", "dw-trade", "dws_trade_sales_1d", []string{"dwd_trade_order_di"}},                  // 合法
	{"user_value", "dw-user", "dws_user_value_1d", []string{"dwd_user_profile", "dws_trade_sales_1d"}}, // 同层
	{"churn_feature", "ml-team", "ml_churn_feature", []string{"ads_finance_report"}},                   // 合法
	{"ops_backfill", "", "dwd_user_profile", []string{"ads_finance_report"}},                           // 反向
	{"share_feature", "bi-team", "ads_finance_report", []string{"ml_churn_feature"}},                   // APP 被消费
}

func main() {
	byName := map[string]dataset{}
	for _, d := range datasets {
		byName[d.name] = d
	}
	var errs, warns []string
	for _, p := range pipelines {
		if p.owner == "" {
			warns = append(warns, "[W] 任务 "+p.name+" 没有 owner")
		}
		out, ok := byName[p.out]
		if !ok {
			errs = append(errs, "[R0] 输出数据集未登记："+p.out)
			continue
		}
		for _, src := range p.in {
			s, ok := byName[src]
			if !ok {
				errs = append(errs, "[R0] 输入数据集未登记："+src)
				continue
			}
			if rank[s.layer] > rank[out.layer] { // R1：只能上游 → 下游
				errs = append(errs, fmt.Sprintf("[R1] %s: %s(%s) -> %s(%s) 反向依赖", p.name, src, s.layer, p.out, out.layer))
			}
			if s.layer == "ODS" && (out.layer == "DWS" || out.layer == "ADS") { // R2：不许跳层
				errs = append(errs, fmt.Sprintf("[R2] %s: ODS 跳过 DWD 直写 %s（无例外工单）", p.name, out.layer))
			}
			if s.layer == "APP" { // R4：APP 是终端，不能再当输入
				errs = append(errs, fmt.Sprintf("[R4] %s: APP 数据集 %s 被当作输入", p.name, src))
			}
		}
	}
	for _, d := range datasets { // R3：四项元数据一个都不能缺
		var miss []string
		for _, f := range []struct {
			ok   bool
			name string
		}{{d.owner != "", "owner"}, {d.sla > 0, "SLA"}, {d.class != "", "分级"}, {d.keep > 0, "留存期"}} {
			if !f.ok {
				miss = append(miss, f.name)
			}
		}
		if len(miss) > 0 {
			errs = append(errs, fmt.Sprintf("[R3] %s(%s) 缺：%s", d.name, d.layer, strings.Join(miss, ", ")))
		}
	}
	score := 100 - 4*len(errs) - 2*len(warns)
	fmt.Printf("数据集 %d 个，任务 %d 个，检查项 %d 条\n", len(datasets), len(pipelines), len(datasets)*4+len(pipelines))
	fmt.Printf("硬错误 %d 条，告警 %d 条，平台分层健康分 %d\n\n", len(errs), len(warns), score)
	for _, e := range errs {
		fmt.Println("  ✗", e)
	}
	for _, w := range warns {
		fmt.Println("  ⚠", w)
	}
}
