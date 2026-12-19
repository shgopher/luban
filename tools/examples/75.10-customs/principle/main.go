// 75.10 跨境物流与关务 —— 原理版：HS 归类规则、申报要素校验、到岸完税价格与税费计算、贸易术语责任对比。
// 纯标准库，零外部依赖；税率/汇率/价格为示例参数（美元 USD、人民币 CNY、汇率 7.10）。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type HSCode struct {
	Code     string
	Name     string
	DutyRate float64 // 关税税率
	VatRate  float64 // 进口增值税率
}

type HSRule struct {
	Material string // 材质
	Usage    string // 用途/品类
	Code     string
	Priority int
}

type SKU struct {
	ID       string
	Name     string
	Material string
	Usage    string
	PriceUSD float64 // 申报单价
	NetKg    float64 // 单件净重
	GrossKg  float64 // 单件毛重
	Origin   string  // 原产国
	HSCode   string
}

type Line struct {
	SKUID      string
	Qty        int
	HsOverride string // 报关员手工改的 HS 编码（空=用 SKU 的）
	NetKgTotal float64
	GrossKgTot float64
}

type Shipment struct {
	ID        string
	Term      string // FOB / CIF / DDP
	Freight   float64
	Insurance float64
	FX        float64 // USD → CNY
	Lines     []Line
}

type Term struct {
	Code          string
	Name          string
	SellerFreight bool
	SellerInsure  bool
	SellerDuty    bool
}

var hsCodes = map[string]HSCode{
	"9617": {"9617", "真空保温容器（保温杯/壶）", 0.12, 0.13},
	"7323": {"7323", "不锈钢厨房或餐桌用器具", 0.18, 0.13},
	"7013": {"7013", "玻璃制餐桌/厨房/室内用器皿", 0.20, 0.13},
	"3924": {"3924", "塑料制餐桌/厨房用具", 0.08, 0.13},
}

var hsRules = []HSRule{
	{"不锈钢", "真空保温容器", "9617", 1},
	{"不锈钢", "器具", "7323", 2},
	{"玻璃", "器皿", "7013", 1},
	{"塑料", "餐厨", "3924", 1},
}

var terms = map[string]Term{
	"FOB": {"FOB", "装运港船上交货", false, false, false},
	"CIF": {"CIF", "成本加保险费加运费", true, true, false},
	"DDP": {"DDP", "完税后交货", true, true, true},
}

var skus = map[string]SKU{
	"SKU-1001": {"SKU-1001", "保温杯 500ml 304 内胆", "不锈钢", "真空保温容器", 12.00, 0.35, 0.50, "中国", ""},
	"SKU-1002": {"SKU-1002", "玻璃杯 500ml", "玻璃", "器皿", 6.00, 0.45, 0.60, "中国", ""},
	"SKU-1003": {"SKU-1003", "塑料运动水壶 600ml", "塑料", "餐厨", 3.00, 0.15, 0.20, "中国", ""},
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// classifyHS：按优先级取第一条「材质+用途」都命中的规则
func classifyHS(rules []HSRule, material, usage string) (string, bool) {
	cp := append([]HSRule{}, rules...)
	sort.SliceStable(cp, func(i, j int) bool { return cp[i].Priority < cp[j].Priority })
	for _, r := range cp {
		if r.Material == material && strings.Contains(usage, r.Usage) {
			return r.Code, true
		}
	}
	return "", false
}

type Calc struct {
	CIF      float64
	Duty     float64
	Vat      float64
	TotalUSD float64
	TotalCNY float64
	GoodsUSD float64
	NetKg    float64
	GrossKg  float64
}

// strictClassify：是否校验「手工 HS 必须与规则归类一致」；反例演示时临时关掉，看海关怎么收
var strictClassify = true

// validateLines：申报要素校验（HS 合法、与归类一致、净重 = 数量×单件净重、毛重 ≥ 净重）
func validateLines(s SKU, l Line) (string, []string) {
	hs := l.HsOverride
	if hs == "" {
		hs = s.HSCode
	}
	var errs []string
	code, ok := hsCodes[hs]
	if !ok {
		errs = append(errs, fmt.Sprintf("%s HS 编码 %q 不存在", l.SKUID, hs))
	} else {
		expect, _ := classifyHS(hsRules, s.Material, s.Usage)
		if strictClassify && expect != "" && expect != hs {
			errs = append(errs, fmt.Sprintf("%s 归入 %s（%s），与规则归类的 %s 不一致", l.SKUID, hs, code.Name, expect))
		}
	}
	wantNet := float64(l.Qty) * s.NetKg
	if math.Abs(l.NetKgTotal-wantNet) > 0.01 {
		errs = append(errs, fmt.Sprintf("%s 净重不符：%d 件 × %.2f kg = %.2f kg，申报 %.2f kg", l.SKUID, l.Qty, s.NetKg, wantNet, l.NetKgTotal))
	}
	if l.GrossKgTot < l.NetKgTotal-1e-9 {
		errs = append(errs, fmt.Sprintf("%s 毛重 %.2f kg < 净重 %.2f kg", l.SKUID, l.GrossKgTot, l.NetKgTotal))
	}
	return hs, errs
}

func calcShipment(sh Shipment) (Calc, []string) {
	var c Calc
	var errs []string
	for _, l := range sh.Lines {
		s, ok := skus[l.SKUID]
		if !ok {
			errs = append(errs, "SKU 不存在："+l.SKUID)
			continue
		}
		_, e := validateLines(s, l)
		errs = append(errs, e...)
		c.GoodsUSD += float64(l.Qty) * s.PriceUSD
		c.NetKg += l.NetKgTotal
		c.GrossKg += l.GrossKgTot
	}
	if len(errs) > 0 {
		return c, errs
	}
	// CIF = 货值 + 运费 + 保险；多行按货值占比分摊 CIF，再逐行算关税与增值税
	c.CIF = round2(c.GoodsUSD + sh.Freight + sh.Insurance)
	var duty, vat float64
	for _, l := range sh.Lines {
		s := skus[l.SKUID]
		hs := l.HsOverride
		if hs == "" {
			hs = s.HSCode
		}
		code := hsCodes[hs]
		share := float64(l.Qty) * s.PriceUSD / c.GoodsUSD
		lineCIF := c.CIF * share
		d := round2(lineCIF * code.DutyRate)
		v := round2((lineCIF + d) * code.VatRate)
		duty += d
		vat += v
	}
	c.Duty = round2(duty)
	c.Vat = round2(vat)
	c.TotalUSD = round2(c.CIF + c.Duty + c.Vat)
	c.TotalCNY = round2(c.TotalUSD * sh.FX)
	return c, nil
}

// sellerCost：按贸易术语看卖方承担哪些费用
func sellerCost(t Term, c Calc, freight, insurance float64) float64 {
	s := 0.0
	if t.SellerFreight {
		s += freight
	}
	if t.SellerInsure {
		s += insurance
	}
	if t.SellerDuty {
		s += c.Duty
	}
	return round2(s)
}

func fmtLines(ls []Line) string {
	parts := []string{}
	for _, l := range ls {
		parts = append(parts, fmt.Sprintf("%s×%d", l.SKUID, l.Qty))
	}
	return strings.Join(parts, "+")
}

func main() {
	fmt.Println("== 1. HS 归类规则：按 材质+用途 与优先级归类 ==")
	ids := []string{"SKU-1001", "SKU-1002", "SKU-1003"}
	for _, id := range ids {
		s := skus[id]
		code, ok := classifyHS(hsRules, s.Material, s.Usage)
		if ok {
			skus[id] = SKU{s.ID, s.Name, s.Material, s.Usage, s.PriceUSD, s.NetKg, s.GrossKg, s.Origin, code}
		}
		c := hsCodes[code]
		fmt.Printf("  %s %s：材质“%s” 用途“%s” → HS %s（%s），关税率 %.0f%%，增值税率 %.0f%%\n",
			id, s.Name, s.Material, s.Usage, code, c.Name, c.DutyRate*100, c.VatRate*100)
	}
	// 反例：保温杯被手工归到 7323
	fmt.Printf("  反例：保温杯若归到 7323（%s），关税率 %.0f%%，比 9617 的 %.0f%% 多 %.0f 个百分点\n\n",
		hsCodes["7323"].Name, hsCodes["7323"].DutyRate*100, hsCodes["9617"].DutyRate*100,
		(hsCodes["7323"].DutyRate-hsCodes["9617"].DutyRate)*100)

	fmt.Println("== 2. 申报要素校验：1 票通过 + 4 票被拦（净重不符 / 毛重小于净重 / 编码不存在 / 与规则归类不一致） ==")
	base := Shipment{ID: "EXP-01", Term: "DDP", Freight: 220, Insurance: 8, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1001", Qty: 200, NetKgTotal: 70, GrossKgTot: 100}}}
	badNet := Shipment{ID: "EXP-03", Term: "CIF", Freight: 150, Insurance: 6, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1001", Qty: 200, NetKgTotal: 55, GrossKgTot: 100}}}
	badGross := Shipment{ID: "EXP-04", Term: "CIF", Freight: 150, Insurance: 6, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1002", Qty: 100, NetKgTotal: 45, GrossKgTot: 40}}}
	badHS := Shipment{ID: "EXP-05", Term: "CIF", Freight: 150, Insurance: 6, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1003", Qty: 100, HsOverride: "1234", NetKgTotal: 15, GrossKgTot: 20}}}
	badCls := Shipment{ID: "EXP-06", Term: "CIF", Freight: 150, Insurance: 6, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1001", Qty: 200, HsOverride: "7323", NetKgTotal: 70, GrossKgTot: 100}}}
	for _, sh := range []Shipment{base, badNet, badGross, badHS, badCls} {
		_, errs := calcShipment(sh)
		if len(errs) == 0 {
			fmt.Printf("  %s 通过校验（%s）\n", sh.ID, fmtLines(sh.Lines))
		} else {
			for _, e := range errs {
				fmt.Printf("  %s 被拦：%s\n", sh.ID, e)
			}
		}
	}
	fmt.Println()

	fmt.Println("== 3. 到岸完税价格与税费：CIF = 货值 + 运费 + 保险；关税 = CIF × 关税率；增值税 = (CIF + 关税) × 13% ==")
	sh1 := base
	sh2 := Shipment{ID: "EXP-02", Term: "DDP", Freight: 160, Insurance: 5, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1002", Qty: 300, NetKgTotal: 135, GrossKgTot: 180}}}
	for _, sh := range []Shipment{sh1, sh2} {
		c, errs := calcShipment(sh)
		if len(errs) > 0 {
			fmt.Printf("  %s 有错：%v\n", sh.ID, errs)
			continue
		}
		fmt.Printf("  %s（%s）货值 %.2f + 运费 %.2f + 保险 %.2f = CIF %.2f USD；关税 %.2f，增值税 %.2f，合计 %.2f USD = %.2f 元\n",
			sh.ID, fmtLines(sh.Lines), c.GoodsUSD, sh.Freight, sh.Insurance, c.CIF, c.Duty, c.Vat, c.TotalUSD, c.TotalCNY)
	}
	// 反例对照：关掉「归类一致性校验」后，报关员把 EXP-01 的保温杯手工归到 7323，海关照 18% 收
	c1, _ := calcShipment(sh1)
	shWrong := Shipment{ID: "EXP-01W", Term: "DDP", Freight: 220, Insurance: 8, FX: 7.10,
		Lines: []Line{{SKUID: "SKU-1001", Qty: 200, HsOverride: "7323", NetKgTotal: 70, GrossKgTot: 100}}}
	strictClassify = false
	cw, _ := calcShipment(shWrong)
	strictClassify = true
	fmt.Printf("  对照（关闭归类一致性校验）：保温杯手工归 7323——关税 %.2f → %.2f（多 %.2f），增值税 %.2f → %.2f，合计 %.2f → %.2f USD（多 %.2f USD = %.2f 元）\n\n",
		c1.Duty, cw.Duty, cw.Duty-c1.Duty, c1.Vat, cw.Vat, c1.TotalUSD, cw.TotalUSD, cw.TotalUSD-c1.TotalUSD, (cw.TotalUSD-c1.TotalUSD)*sh1.FX)

	fmt.Println("== 4. 贸易术语：同一票 EXP-01，FOB / CIF / DDP 下卖方承担的费用 ==")
	for _, t := range []string{"FOB", "CIF", "DDP"} {
		tm := terms[t]
		sc := sellerCost(tm, c1, sh1.Freight, sh1.Insurance)
		fmt.Printf("  %s（%s）：运费 %v + 保险 %v + 关税 %v → 卖方承担 %.2f USD，折每件 %.2f USD\n",
			tm.Code, tm.Name, tm.SellerFreight, tm.SellerInsure, tm.SellerDuty, sc, sc/200)
	}
	fmt.Println("\n== 5. 结论 ==")
	fmt.Printf("跨境关务的三道闸：HS 归类决定税率（归错 7323 多缴 %.2f 美元），申报要素必须与主数据对得上（净重/毛重/编码），\n", cw.TotalUSD-c1.TotalUSD)
	fmt.Printf("报价前按贸易术语算清谁付运费保险和关税——报 DDP 却按 FOB 成本报价，每件少算 %.2f 美元。\n", sellerCost(terms["DDP"], c1, sh1.Freight, sh1.Insurance)/200)
}
