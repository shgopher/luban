package main

import (
	"fmt"
	"sort"
)

// 元素类型决定"哪几类 STRIDE 适用"——这张矩阵是威胁枚举的起点，
// 没有它就只能凭经验拍脑袋，漏掉的往往是数据存储的篡改与数据流的泄露。
type elemType string

const (
	external elemType = "外部实体"
	process  elemType = "进程"
	store    elemType = "数据存储"
	flow     elemType = "数据流"
)

// 微软给出的经典适用矩阵：外部实体只受 S/R，进程六类全受。
var matrix = map[elemType][]string{
	external: {"S", "R"},
	process:  {"S", "T", "R", "I", "D", "E"},
	store:    {"T", "R", "I", "D"},
	flow:     {"T", "I", "D"},
}

var catName = map[string]string{
	"S": "Spoofing 身份伪造", "T": "Tampering 数据篡改", "R": "Repudiation 抵赖",
	"I": "Information disclosure 信息泄露", "D": "DoS 拒绝服务", "E": "Elevation 提权",
}

type threat struct {
	elem   string
	etype  elemType
	cat    string
	desc   string
	live   int // 可利用性 1-4：4=无需认证、3=需普通账号、2=需内部权限、1=需物理/供应链
	impact int // 影响 1-4：4=批量资金/全量用户数据、3=单用户资金、2=内部数据、1=体验
}

func (t threat) score() int { return t.live * t.impact }

func main() {
	elems := []struct {
		name  string
		etype elemType
	}{
		{"浏览器", external}, {"运营后台", external}, {"API 网关", process},
		{"订单服务", process}, {"MySQL 订单库", store}, {"支付回调", flow}, {"Kafka 订单事件", flow},
	}

	// 人工认领的威胁：每条都必须落在"元素 + STRIDE 类别"上，不落在元素上的威胁说明还没建模
	threats := []threat{
		{"浏览器", external, "S", "C 端 token 可被复制到其他设备重放（无设备指纹绑定）", 4, 2},
		{"运营后台", external, "S", "后台账号共享，操作无法归到人", 3, 3},
		{"运营后台", external, "R", "批量改价无审批留痕，事后否认", 2, 3},
		{"API 网关", process, "S", "仅校验签名不校验来源，伪造回调", 3, 4},
		{"API 网关", process, "T", "网关层重写 header 时未校验内部头，可注入 X-User-Id", 4, 4},
		{"API 网关", process, "R", "网关日志只记路径不记主体，事后查不到谁调的", 2, 2},
		{"API 网关", process, "I", "错误响应回显堆栈与内网地址", 4, 2},
		{"API 网关", process, "D", "单 IP 无限流，被刷下单接口", 4, 3},
		{"API 网关", process, "E", "调试路由 /internal/* 未摘除，绕过鉴权直连后端", 3, 4},
		{"订单服务", process, "S", "服务间调用用固定共享密钥，无法区分调用方", 2, 4},
		{"订单服务", process, "T", "下单金额取自客户端，服务端不复算", 3, 4},
		{"订单服务", process, "R", "状态机变更无审计事件，用户投诉无法举证", 2, 3},
		{"订单服务", process, "I", "订单查询未校验归属，遍历 order_id 拉全站订单", 3, 4},
		{"订单服务", process, "D", "单次请求触发全表扫描，10 个并发打满 DB", 4, 2},
		{"订单服务", process, "E", "反序列化未限制类型，可构造任意对象", 2, 4},
		{"MySQL 订单库", store, "T", "应用账号拥有 DROP 权限，被利用即可删库", 2, 4},
		{"MySQL 订单库", store, "R", "无 binlog 归档，无法还原谁在何时改了什么", 1, 3},
		{"MySQL 订单库", store, "I", "备份文件未加密，落地在对象存储公共读桶", 2, 4},
		{"MySQL 订单库", store, "D", "慢查询无超时，一条大 SQL 拖垮实例", 3, 3},
		{"支付回调", flow, "T", "回调 body 未验签，可伪造支付成功", 4, 4},
		{"支付回调", flow, "I", "回调 URL 带订单明文信息，出现在第三方日志", 2, 2},
		{"支付回调", flow, "D", "回调重试无幂等键，重复入账", 3, 4},
		{"Kafka 订单事件", flow, "T", "生产端可写任意 topic，伪造已支付事件", 2, 4},
		{"Kafka 订单事件", flow, "I", "事件含用户手机号明文，全链路可订阅", 2, 3},
	}

	// 一、适用矩阵：每个元素按类型生成"应检查"的威胁类别数
	fmt.Println("【一】DFD 元素 × STRIDE 适用矩阵（应检查的格子数）")
	fmt.Printf("%-14s %-10s %s\n", "元素", "类型", "应检查类别")
	totalCells := 0
	for _, e := range elems {
		cats := matrix[e.etype]
		totalCells += len(cats)
		fmt.Printf("%-14s %-10s %d 类：%v\n", e.name, e.etype, len(cats), cats)
	}
	fmt.Printf("合计 %d 个格子，人工认领 %d 条威胁 → 覆盖率 %.1f%%\n\n",
		totalCells, len(threats), float64(len(threats))/float64(totalCells)*100)

	// 二、按 STRIDE 分类计数
	fmt.Println("【二】威胁按 STRIDE 分布（看哪一类被系统性漏掉）")
	byCat := map[string]int{}
	riskByCat := map[string]int{}
	for _, t := range threats {
		byCat[t.cat]++
		riskByCat[t.cat] += t.score()
	}
	for _, c := range []string{"S", "T", "R", "I", "D", "E"} {
		fmt.Printf("%-32s %2d 条   风险分合计 %3d\n", catName[c], byCat[c], riskByCat[c])
	}

	// 三、总分与排序
	var totalRisk int
	for _, t := range threats {
		totalRisk += t.score()
	}
	sorted := append([]threat(nil), threats...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].score() != sorted[j].score() {
			return sorted[i].score() > sorted[j].score()
		}
		return sorted[i].desc < sorted[j].desc
	})

	fmt.Printf("\n【三】风险分 = 可利用性 × 影响（满分 16），合计 %d 分\n", totalRisk)
	fmt.Printf("%-3s %-6s %-14s %-4s %-4s %-4s %s\n", "#", "类别", "元素", "可用", "影响", "分值", "威胁")
	for i, t := range sorted[:8] {
		fmt.Printf("%-3d %-6s %-14s %-4d %-4d %-4d %s\n", i+1, t.cat, t.elem, t.live, t.impact, t.score(), t.desc)
	}

	// 四、帕累托：前 20% 的威胁占多少风险
	cut := len(sorted) / 5
	if cut < 1 {
		cut = 1
	}
	var topRisk int
	for _, t := range sorted[:cut] {
		topRisk += t.score()
	}
	fmt.Printf("\n【四】帕累托：前 %d 条（%.0f%%）合计 %d 分，占总风险 %.1f%%\n",
		cut, 100*float64(cut)/float64(len(sorted)), topRisk, 100*float64(topRisk)/float64(totalRisk))

	// 五、修复门槛
	thresholds := []int{12, 9, 6}
	for _, th := range thresholds {
		n, r := 0, 0
		for _, t := range threats {
			if t.score() >= th {
				n++
				r += t.score()
			}
		}
		fmt.Printf("分值 ≥ %2d：%2d 条（%.0f%% 的条数），压掉 %3d 分 = 总风险的 %.1f%%\n",
			th, n, 100*float64(n)/float64(len(threats)), r, 100*float64(r)/float64(totalRisk))
	}

	// 六、只修两类能降多少
	for _, cats := range [][]string{{"E", "S"}, {"T", "I"}} {
		r := 0
		for _, t := range threats {
			for _, c := range cats {
				if t.cat == c {
					r += t.score()
					break
				}
			}
		}
		fmt.Printf("只修 %v：压掉 %d 分（%.1f%%）\n", cats, r, 100*float64(r)/float64(totalRisk))
	}
}