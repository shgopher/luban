package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type CR struct {
	ID       string            `json:"id"`
	Source   string            `json:"source"`
	Change   string            `json:"change"`
	Impact   map[string]string `json:"impact"`
	Cost     int               `json:"cost"`
	TradeOff string            `json:"trade_off"`
	Approver []string          `json:"approver"`
	Window   string            `json:"window"`
	Rollback string            `json:"rollback"`
	Channel  string            `json:"channel"`
	Reenter  bool              `json:"reenter"`
}

var impactKeys = []string{"data_model", "api_contract", "downstream", "slo", "compliance", "test", "docs", "ops"}

func fail(code int, format string, args ...any) {
	fmt.Printf("RESULT=拒绝 exit=%d\n", code)
	fmt.Printf("REASON="+format+"\n", args...)
	os.Exit(code)
}

func appendLedger(path, crID, outcome string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fail(10, "打开决策台账失败：%v", err)
	}
	defer f.Close()
	rec := fmt.Sprintf(`{"cr":%q,"outcome":%q}`+"\n", crID, outcome)
	if _, err := f.WriteString(rec); err != nil {
		fail(11, "写入决策台账失败：%v", err)
	}
}

func main() {
	crPath := flag.String("cr", "cr.yaml.json", "变更单 JSON 文件")
	basePath := flag.String("base", "baseline.json", "基线 JSON 文件")
	apply := flag.Bool("apply", false, "落账：向台账追加一条放行记录；默认只读观察")
	withdraw := flag.Bool("withdraw", false, "撤回：向台账追加一条撤销记录；与 -apply 互斥")
	ledger := flag.String("ledger", "decision.jsonl", "决策台账文件")
	flag.Parse()
	if *apply && *withdraw {
		fail(1, "-apply 与 -withdraw 互斥，不能同一次既放行又撤销")
	}
	mode := "观察"
	if *apply {
		mode = "落账"
	}
	if *withdraw {
		mode = "撤回"
	}
	fmt.Printf("MODE=%s\n", mode)

	var cr CR
	raw, err := os.ReadFile(*crPath)
	if err != nil {
		fail(2, "读取变更单失败：%v", err)
	}
	if err := json.Unmarshal(raw, &cr); err != nil {
		fail(2, "解析变更单失败：%v", err)
	}
	baseRaw, err := os.ReadFile(*basePath)
	if err != nil {
		fail(2, "读取基线失败：%v", err)
	}
	var baseline map[string]int
	if err := json.Unmarshal(baseRaw, &baseline); err != nil {
		fail(2, "解析基线失败：%v", err)
	}

	required := map[string]string{
		"source": cr.Source, "change": cr.Change, "cost": fmt.Sprint(cr.Cost),
		"trade_off": cr.TradeOff, "window": cr.Window, "rollback": cr.Rollback,
	}
	var missing []string
	for _, k := range []string{"source", "change", "cost", "trade_off", "window", "rollback"} {
		if required[k] == "" || required[k] == "0" {
			missing = append(missing, k)
		}
	}
	if len(cr.Approver) == 0 {
		missing = append(missing, "approver")
	}
	impactMissing := []string{}
	for _, k := range impactKeys {
		if strings.TrimSpace(cr.Impact[k]) == "" {
			impactMissing = append(impactMissing, k)
		}
	}
	if len(missing) > 0 || len(impactMissing) > 0 {
		sort.Strings(missing)
		sort.Strings(impactMissing)
		fail(3, "必填缺失=%v 影响八项缺失=%v；缺一项就不能定价", missing, impactMissing)
	}

	validChannel := map[string]bool{"swap": true, "next": true, "emergency": true, "wont": true}
	if !validChannel[cr.Channel] {
		fail(4, "通道=%q 不在四条通道内（swap/next/emergency/wont）", cr.Channel)
	}
	hasApprover := func(name string) bool {
		for _, a := range cr.Approver {
			if a == name {
				return true
			}
		}
		return false
	}
	class := "III"
	if cr.Channel == "emergency" || strings.Contains(cr.Impact["data_model"], "有") ||
		strings.Contains(cr.Impact["api_contract"], "有") || strings.Contains(cr.Impact["compliance"], "有") ||
		strings.Contains(cr.Impact["downstream"], "有") {
		class = "I"
	} else if cr.Cost > 0 || strings.Contains(cr.Impact["slo"], "有") {
		class = "II"
	}
	var need []string
	if class == "I" {
		need = []string{"架构评审", "业务负责人"}
		if cr.Channel == "emergency" {
			need = append(need, "技术负责人")
		}
	} else if class == "II" {
		need = []string{"产品负责人", "技术负责人"}
	}
	for _, a := range need {
		if !hasApprover(a) {
			fail(5, "%s 类变更缺审批人 %s", class, a)
		}
	}
	if cr.Channel == "emergency" && !cr.Reenter {
		fail(6, "紧急通道没有写明复议条件；必须留复发条件供复盘")
	}
	if cr.Channel == "swap" {
		outDays, ok := baseline[cr.TradeOff]
		if !ok {
			fail(7, "换出项 %q 不在基线中；答不出减哪一条就是延期", cr.TradeOff)
		}
		if outDays < cr.Cost {
			fail(8, "换出 %d 人日 < 换入 %d 人日；不是等量交换", outDays, cr.Cost)
		}
	}
	if cr.Cost <= 0 || cr.Cost > 1000 {
		fail(9, "代价 %d 人日不在 1..1000 的可信区间；请重新估算", cr.Cost)
	}

	fmt.Printf("CR=%s 通道=%s 代价=%d 人日 换出=%s\n", cr.ID, cr.Channel, cr.Cost, cr.TradeOff)
	fmt.Printf("必填=7/7 影响八项=8/8 分级=%s 审批=%s\n", class, strings.Join(cr.Approver, ","))
	fmt.Printf("生效=%s 退路=%s\n", cr.Window, cr.Rollback)
	if *withdraw {
		appendLedger(*ledger, cr.ID, "撤销")
		fmt.Printf("LEDGER=%s 追加 outcome=撤销\n", *ledger)
		fmt.Println("GATE=已撤回，原交换不执行；旧记录保留供追溯")
		fmt.Println("RESULT=通过 exit=0")
		return
	}
	if *apply {
		appendLedger(*ledger, cr.ID, "放行")
		fmt.Printf("LEDGER=%s 追加 outcome=放行\n", *ledger)
	} else {
		fmt.Println("LEDGER=未写入（默认只读观察）")
	}
	fmt.Println("GATE=放行 决策已留痕，可执行等价交换并更新验收标准")
	fmt.Println("RESULT=通过 exit=0")
}
