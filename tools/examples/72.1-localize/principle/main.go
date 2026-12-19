// 72.1 多语言与本地化 · 地址/姓名/电话/度量衡增补 · 原理版：纯 Go 标准库。
package main

import (
	"fmt"
	"strings"
)

// 1) 地址：同一份结构化地址，按国家模板渲染；模板是数据，不是 if。
type address struct{ street, houseNo, postal, city, region string }

func formatAddress(a address, tpl []string) string {
	rep := strings.NewReplacer("{street}", a.street, "{house_no}", a.houseNo,
		"{postal}", a.postal, "{city}", a.city, "{region}", a.region)
	out := make([]string, 0, len(tpl))
	for _, line := range tpl {
		out = append(out, rep.Replace(line))
	}
	return strings.Join(out, " / ")
}

// 2) 姓名：名在前还是姓在前由地区决定；排序键始终是「姓 + 名」。
func displayName(given, family, region string) (display, sortKey string) {
	switch region {
	case "CN", "JP", "KR":
		return family + given, family + " " + given
	default:
		return given + " " + family, family + " " + given
	}
}

// 3) 电话：去本地前导 0，拼成 E.164（+国家码 + 国内有效号码），并校验位数。
type phoneRule struct {
	code       string
	trunk      string
	minN, maxN int
}

var rules = map[string]phoneRule{
	"DE": {"+49", "0", 9, 11}, "US": {"+1", "", 10, 10},
	"JP": {"+81", "0", 9, 10}, "CN": {"+86", "0", 11, 11},
}

func normalizePhone(region, raw string) (string, error) {
	r, ok := rules[region]
	if !ok {
		return "", fmt.Errorf("未知地区: %s", region)
	}
	var b strings.Builder
	for _, c := range raw {
		if c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	digits := strings.TrimPrefix(b.String(), r.trunk)
	if len(digits) < r.minN || len(digits) > r.maxN {
		return "", fmt.Errorf("号码位数不符 %s: 国内有效号码 %d 位，要求 %d-%d 位",
			region, len(digits), r.minN, r.maxN)
	}
	return r.code + digits, nil
}

// 4) 度量衡：内部标准单位是克；展示边界才换算成磅、斤等。
const gramsPerLb = 453.59237

func main() {
	fmt.Println("== 1. 地址模板 ==")
	fmt.Println("  DE:", formatAddress(address{"Hauptstraße", "12", "10115", "Berlin", ""},
		[]string{"{street} {house_no}", "{postal} {city}"}))
	fmt.Println("  US:", formatAddress(address{"Market St", "1", "94103", "San Francisco", "CA"},
		[]string{"{street} {house_no}", "{city}, {region} {postal}"}))
	fmt.Println("  JP:", formatAddress(address{"Chiyoda", "1-1", "100-0001", "Chiyoda-ku", "Tokyo"},
		[]string{"〒{postal}", "{region} {city} {street} {house_no}"}))

	fmt.Println("== 2. 姓名顺序 ==")
	for _, x := range []struct{ g, f, r string }{{"明", "张", "CN"}, {"Ellen", "Ripley", "US"}, {"花子", "山田", "JP"}} {
		d, k := displayName(x.g, x.f, x.r)
		fmt.Printf("  %s: display=%s | sortKey=%s\n", x.r, d, k)
	}

	fmt.Println("== 3. 电话 E.164 规范化 ==")
	for _, x := range []struct{ r, raw string }{{"DE", "030 12345678"}, {"US", "(415) 555-2671"},
		{"JP", "03-1234-5678"}, {"CN", "138 0013 8000"}, {"DE", "12345"}} {
		p, err := normalizePhone(x.r, x.raw)
		if err != nil {
			fmt.Printf("  %s %-16q → 拒绝: %v\n", x.r, x.raw, err)
		} else {
			fmt.Printf("  %s %-16q → %s\n", x.r, x.raw, p)
		}
	}

	fmt.Println("== 4. 度量衡换算：0.5 kg 卖 €5.99 ==")
	fmt.Printf("  单位价：€%.2f/kg；同一件折合 %.2f lb，$%.2f/lb（1 lb = %.5f g）\n",
		5.99/0.5, 500/gramsPerLb, 5.99/0.5*gramsPerLb/1000, gramsPerLb)
}
