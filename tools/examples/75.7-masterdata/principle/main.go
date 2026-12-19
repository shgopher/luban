// 75.7 商品主数据与批次追溯 · 原理版：纯 Go 标准库，不连数据库。
// 四件事：类目属性校验（必填/枚举/单位换算）、渠道映射冲突、
// 批次 FEFO 分配（跳过过期/冻结、近效预警）、按批次召回影响面。
package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type attrDef struct {
	key      string
	required bool
	kind     string   // "enum" | "num"
	enum     []string // kind=enum 允许值
	min, max float64  // kind=num 允许范围
	unit     string   // kind=num 基准单位
}

// 类目「保温杯」的属性模板：容量必填、数值 200–2000 ml；颜色/材质枚举必填
var tpl = []attrDef{
	{"容量", true, "num", nil, 200, 2000, "ml"},
	{"颜色", true, "enum", []string{"白", "黑", "蓝"}, 0, 0, ""},
	{"材质", true, "enum", []string{"304", "316"}, 0, 0, ""},
	{"保温时长", false, "num", nil, 1, 24, "h"},
}

// validate 返回 (归一化后的属性, 错误列表)。
func validate(attrs map[string]string) (map[string]string, []string) {
	out := map[string]string{}
	var errs []string
	for _, d := range tpl {
		raw, ok := attrs[d.key]
		if !ok || strings.TrimSpace(raw) == "" {
			if d.required {
				errs = append(errs, "缺必填属性："+d.key)
			}
			continue
		}
		if d.kind == "enum" {
			hit := false
			for _, v := range d.enum {
				if raw == v {
					hit = true
				}
			}
			if !hit {
				errs = append(errs, fmt.Sprintf("%s=%q 不在枚举 %v 内", d.key, raw, d.enum))
				continue
			}
			out[d.key] = raw
			continue
		}
		// 数值属性：允许带单位，统一换算到基准单位（1 L = 1000 ml）
		num, unit := splitNumUnit(raw)
		if num < 0 {
			errs = append(errs, fmt.Sprintf("%s=%q 不是数值", d.key, raw))
			continue
		}
		if unit == "L" && d.unit == "ml" {
			num, unit = num*1000, "ml"
		}
		if unit != d.unit {
			errs = append(errs, fmt.Sprintf("%s 单位 %q 不是 %s", d.key, unit, d.unit))
			continue
		}
		if num < d.min || num > d.max {
			errs = append(errs, fmt.Sprintf("%s=%.0f%s 超出范围 [%.0f, %.0f]%s", d.key, num, d.unit, d.min, d.max, d.unit))
			continue
		}
		out[d.key] = fmt.Sprintf("%.0f%s", num, d.unit)
	}
	return out, errs
}

func splitNumUnit(s string) (float64, string) {
	i := 0
	for i < len(s) && (s[i] == '.' || s[i] == '-' || (s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	if i == 0 {
		return -1, ""
	}
	var f float64
	if _, err := fmt.Sscanf(s[:i], "%g", &f); err != nil {
		return -1, ""
	}
	return f, strings.TrimSpace(s[i:])
}

type mapping struct {
	channel string // 自营 / 淘宝 / 京东
	code    string // 渠道编码
	sku     string
}

// bind 校验：一个渠道内一个 SKU 只能有一个编码；一个渠道编码只能绑一个 SKU。
func bind(existing []mapping, m mapping) ([]mapping, error) {
	for _, e := range existing {
		if e.channel == m.channel && e.code == m.code && e.sku != m.sku {
			return existing, fmt.Errorf("渠道 %s 的编码 %s 已绑定 %s，不能再绑 %s", m.channel, m.code, e.sku, m.sku)
		}
		if e.channel == m.channel && e.sku == m.sku && e.code != m.code {
			return existing, fmt.Errorf("SKU %s 在渠道 %s 已绑定编码 %s，不能再绑 %s", m.sku, m.channel, e.code, m.code)
		}
	}
	return append(existing, m), nil
}

type batch struct {
	no        string
	sku       string
	expiry    string // YYYY-MM-DD
	qty       int
	frozen    bool
	warehouse string
}

type alloc struct {
	batchNo string
	qty     int
	days    int
	warn    bool
}

// fefo 按先到期先出分配：跳过冻结、跳过已过期（expiry < today）、跳过效期剩余不足 minDays 的。
func fefo(bs []batch, sku, today string, need, minDays int) ([]alloc, int, []string) {
	t0, _ := time.Parse("2006-01-02", today)
	order := make([]batch, 0)
	var skips []string
	for _, b := range bs {
		if b.sku != sku || b.qty <= 0 {
			continue
		}
		exp, _ := time.Parse("2006-01-02", b.expiry)
		days := int(exp.Sub(t0).Hours() / 24)
		if b.frozen {
			skips = append(skips, fmt.Sprintf("%s 已冻结（%d 件）", b.no, b.qty))
			continue
		}
		if days < 0 {
			skips = append(skips, fmt.Sprintf("%s 已过期 %d 天（%d 件）", b.no, -days, b.qty))
			continue
		}
		if days < minDays {
			skips = append(skips, fmt.Sprintf("%s 剩余效期 %d 天 < 禁发线 %d 天（%d 件）", b.no, days, minDays, b.qty))
			continue
		}
		order = append(order, b)
	}
	sort.Slice(order, func(i, j int) bool { return order[i].expiry < order[j].expiry })
	var out []alloc
	left := need
	for _, b := range order {
		if left == 0 {
			break
		}
		take := b.qty
		if take > left {
			take = left
		}
		exp, _ := time.Parse("2006-01-02", b.expiry)
		days := int(exp.Sub(t0).Hours() / 24)
		out = append(out, alloc{b.no, take, days, days < 90})
		left -= take
	}
	return out, left, skips
}

type shipment struct {
	orderNo  string
	batchNo  string
	customer string
	qty      int
	state    string // 已签收 / 在途
}

func main() {
	fmt.Println("== 1. 类目属性校验（保温杯模板）==")
	cases := []struct {
		name  string
		attrs map[string]string
	}{
		{"SKU-1001", map[string]string{"容量": "500ml", "颜色": "白", "材质": "304", "保温时长": "12h"}},
		{"SKU-1002", map[string]string{"容量": "0.5L", "颜色": "黑", "材质": "316"}},
		{"SKU-1003", map[string]string{"颜色": "黑", "材质": "316"}},
		{"SKU-1004", map[string]string{"容量": "500ml", "颜色": "黑", "材质": "201"}},
		{"SKU-1005", map[string]string{"容量": "5000ml", "颜色": "黑", "材质": "304"}},
	}
	for _, c := range cases {
		norm, errs := validate(c.attrs)
		if len(errs) > 0 {
			fmt.Printf("%s 拒绝：%s\n", c.name, strings.Join(errs, "；"))
			continue
		}
		ks := make([]string, 0, len(norm))
		for k := range norm {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		parts := make([]string, 0, len(ks))
		for _, k := range ks {
			parts = append(parts, k+"="+norm[k])
		}
		fmt.Printf("%s 通过：%s\n", c.name, strings.Join(parts, " "))
	}

	fmt.Println()
	fmt.Println("== 2. 渠道映射绑定 ==")
	var ms []mapping
	try := []mapping{
		{"自营", "C-NV-001", "SKU-1001"},
		{"淘宝", "TB-883001", "SKU-1001"},
		{"京东", "JD-556201", "SKU-1001"},
		{"京东", "JD-556201", "SKU-1002"}, // 一码绑两个 SKU
		{"京东", "JD-556202", "SKU-1001"}, // 一个 SKU 在同一渠道绑两个码
	}
	for _, m := range try {
		next, err := bind(ms, m)
		if err != nil {
			fmt.Printf("拒绝 %s/%s→%s：%v\n", m.channel, m.code, m.sku, err)
			continue
		}
		ms = next
		fmt.Printf("绑定 %s/%s→%s ok\n", m.channel, m.code, m.sku)
	}
	fmt.Printf("有效映射 %d 条\n", len(ms))

	fmt.Println()
	fmt.Println("== 3. FEFO 分配（业务日 2026-12-19，SKU-1001 需求 450 件，禁发线 30 天）==")
	bs := []batch{
		{"B2611", "SKU-1001", "2026-11-30", 60, false, "上海1号仓"},
		{"B2612", "SKU-1001", "2027-01-31", 120, false, "上海1号仓"},
		{"B2703", "SKU-1001", "2027-03-31", 300, false, "上海1号仓"},
		{"B2709", "SKU-1001", "2027-05-31", 200, true, "上海1号仓"},
		{"B2706", "SKU-1001", "2027-06-30", 200, false, "上海1号仓"},
		{"B2609", "SKU-1001", "2027-01-10", 80, false, "上海1号仓"},
	}
	al, left, skips := fefo(bs, "SKU-1001", "2026-12-19", 450, 30)
	for _, s := range skips {
		fmt.Println("跳过：", s)
	}
	for _, a := range al {
		flag := ""
		if a.warn {
			flag = "  ← 近效预警（剩余 < 90 天）"
		}
		fmt.Printf("分配 %s %d 件（剩余效期 %d 天）%s\n", a.batchNo, a.qty, a.days, flag)
	}
	fmt.Printf("合计分配 %d 件，未满足 %d 件\n", 450-left, left)

	fmt.Println()
	fmt.Println("== 4. 追溯：批次 B2703 的去向与召回影响面 ==")
	shs := []shipment{
		{"SO-1771", "B2703", "杭州客户A", 80, "已签收"},
		{"SO-1772", "B2703", "苏州客户B", 100, "已签收"},
		{"SO-1773", "B2703", "南京客户C", 120, "在途"},
		{"SO-1774", "B2706", "无锡客户D", 50, "在途"},
	}
	total, signed, inTransit, orders := 0, 0, 0, 0
	for _, s := range shs {
		if s.batchNo != "B2703" {
			continue
		}
		orders++
		total += s.qty
		if s.state == "已签收" {
			signed += s.qty
		} else {
			inTransit += s.qty
		}
		fmt.Printf("%s %s %d 件（%s）\n", s.orderNo, s.customer, s.qty, s.state)
	}
	fmt.Printf("召回影响：%d 张订单、%d 件；已签收 %d 件需追回，在途 %d 件可拦截\n", orders, total, signed, inTransit)
}
