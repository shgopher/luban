package main

import (
	"fmt"
	"strings"
)

type svc struct {
	name, reason string
	people       int
	dataOwn, slo bool
}

func main() {
	ss := []svc{
		{"order", "业务逻辑", 3, true, true},
		{"payment", "隔离", 3, true, true},
		{"report", "伸缩", 3, false, false},
	}
	infra := map[string]bool{"配置": true, "注册": true, "网关": true, "追踪": false, "指标": true, "鉴权": false}
	legal := map[string]bool{"变更": true, "隔离": true, "伸缩": true}
	n, s, people := 5, 4, 0
	reasonOK, dataOK, sloOK, infraOK := true, true, true, true
	missing := ""
	for _, x := range ss {
		people += x.people
		if !legal[x.reason] {
			reasonOK = false
		}
		if !x.dataOwn {
			dataOK = false
		}
		if !x.slo {
			sloOK = false
		}
	}
	for _, k := range []string{"配置", "注册", "网关", "追踪", "指标", "鉴权"} {
		if !infra[k] {
			infraOK = false
			missing += k + " "
		}
	}
	fmt.Printf("团队 %d 人 / %d 个服务 → 每服务 %d 人\n", people, len(ss), people/len(ss))
	fmt.Printf("关键路径 n=%d s=%d → %s\n", n, s, ok(n <= 3 && s <= 3))
	fmt.Printf("拆分理由 → %s（只允许 变更 / 隔离 / 伸缩）\n", ok(reasonOK))
	fmt.Printf("基础设施 → %s（缺：%s）\n", ok(infraOK), strings.TrimSpace(missing))
	fmt.Printf("数据边界 → %s（report 共享了别人的表）\n", ok(dataOK))
	fmt.Printf("SLO 与值班 → %s（report 未设）\n", ok(sloOK))
	if people/len(ss) == 3 && n <= 3 && s <= 3 && reasonOK && infraOK && dataOK && sloOK {
		fmt.Println("结论：通过，可以拆第一个服务")
		return
	}
	fmt.Println("结论：打回，先补缺项再拆")
}

func ok(b bool) string {
	if b {
		return "通过"
	}
	return "不通过"
}
