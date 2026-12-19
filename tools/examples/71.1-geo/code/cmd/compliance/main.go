// 71.1 增补：测绘与地图合规 —— 发布上线前的工程侧自检小程序
// 只做「配置与数据层面的机械校验」（审图号格式与时效、坐标系一致性、水印、数据新鲜度），
// 不构成法律意见；合规结论以主管部门审核为准。
package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"s701/internal/geo"
)

type mapSource struct {
	Name       string
	CRS        string // 底图/定位声明的坐标系
	AppCRS     string // 业务侧定位坐标系
	ApprovalNo string
	Updated    string // yyyy-mm-dd
	Watermark  bool
}

var approvalRe = regexp.MustCompile(`^(GS|[京沪津渝冀晋蒙辽吉黑苏浙皖闽赣鲁豫鄂湘粤桂琼川贵云藏陕甘青宁新]S)[（(](\d{4})[）)]\d{3,5}号$`)

func checkApproval(no string, asOf time.Time) (string, string) {
	if strings.TrimSpace(no) == "" {
		return "FAIL", "审图号缺失：对外展示地图必须标注审图号"
	}
	m := approvalRe.FindStringSubmatch(no)
	if m == nil {
		return "FAIL", "格式非法：应为 GS(年份)编号号 或 省级简称+字母S(年份)编号号，如 京S(2025)001号"
	}
	year := 0
	fmt.Sscanf(m[2], "%d", &year)
	if year > asOf.Year() {
		return "FAIL", fmt.Sprintf("审图号年份 %d 晚于当前年份 %d", year, asOf.Year())
	}
	if asOf.Year()-year > 3 {
		return "WARN", fmt.Sprintf("审图号年份 %d，距今 %d 年，需复核是否仍对应最新版地图数据", year, asOf.Year()-year)
	}
	return "PASS", "格式与年份通过"
}

func checkSource(s mapSource, asOf time.Time) []string {
	var problems []string
	if st, why := checkApproval(s.ApprovalNo, asOf); st != "PASS" {
		problems = append(problems, st+": "+why)
	}
	if !s.Watermark {
		problems = append(problems, "FAIL: 未配置审图号水印展示位（只在接口头里返回不算展示）")
	}
	if s.CRS != "" && s.AppCRS != "" && strings.ToUpper(s.CRS) != strings.ToUpper(s.AppCRS) {
		// 用北京一个点量化混用后果
		p := geo.Point{Lat: 39.996794, Lng: 116.481050}
		g := geo.WGS84ToGCJ02(p)
		problems = append(problems, fmt.Sprintf("FAIL: 底图坐标系 %s 与定位坐标系 %s 混用（北京同点偏移 %.2f m）",
			s.CRS, s.AppCRS, geo.Haversine(p, g)))
	}
	if t, err := time.Parse("2006-01-02", s.Updated); err != nil {
		problems = append(problems, "FAIL: 更新时间格式非法")
	} else if days := int(asOf.Sub(t).Hours() / 24); days > 540 {
		problems = append(problems, fmt.Sprintf("WARN: 地图数据已 %d 天未更新（>540 天需复核），离线包版本可能过期", days))
	}
	return problems
}

func main() {
	asOf := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	fmt.Println("地图发布合规自检（工程侧机械校验，截至 " + asOf.Format("2006-01-02") + "；不替代主管部门审核）")

	fmt.Println("\n=== 1) 审图号格式与年份校验 ===")
	nos := []string{"GS(2026)1234号", "京S(2025)001号", "GS2026-1234", "GS(2027)0001号", "GS(2019)1234号", ""}
	for _, no := range nos {
		st, why := checkApproval(no, asOf)
		label := no
		if label == "" {
			label = "(空)"
		}
		fmt.Printf("%-14s %-5s %s\n", label, st, why)
	}

	fmt.Println("\n=== 2) 发布配置清单检查 ===")
	sources := []mapSource{
		{"高德底图(GCJ-02)", "GCJ-02", "GCJ-02", "GS(2026)1234号", "2026-10-01", true},
		{"自切WGS84瓦片-无审图号", "WGS84", "WGS84", "", "2026-11-01", true},
		{"自切底图GCJ-02+定位WGS84", "GCJ-02", "WGS84", "GS(2026)1234号", "2026-11-01", true},
		{"旧离线包(2023版)", "GCJ-02", "GCJ-02", "GS(2023)0456号", "2023-03-01", true},
		{"未配置水印的发布包", "GCJ-02", "GCJ-02", "GS(2026)1234号", "2026-11-01", false},
	}
	blocked := 0
	for _, s := range sources {
		ps := checkSource(s, asOf)
		if len(ps) == 0 {
			fmt.Printf("[PASS] %s\n", s.Name)
			continue
		}
		blocked++
		fmt.Printf("[不通过] %s\n", s.Name)
		for _, p := range ps {
			fmt.Printf("    - %s\n", p)
		}
	}
	fmt.Printf("汇总：%d 个发布配置中 %d 个未通过，发布判定 = BLOCKED（须整改后重跑）\n", len(sources), blocked)

	fmt.Println("\n=== 3) 坐标系混用量化（以北京门店为例）===")
	p := geo.Point{Lat: 39.996794, Lng: 116.481050}
	g := geo.WGS84ToGCJ02(p)
	back := geo.GCJ02ToWGS84Iter(g, 3)
	fmt.Printf("定位 WGS84 (%.6f,%.6f) 与底图 GCJ-02 (%.6f,%.6f) 直接相减：偏移 %.2f m → 500 m 围栏必误判\n",
		p.Lat, p.Lng, g.Lat, g.Lng, geo.Haversine(p, g))
	fmt.Printf("统一坐标系（GCJ-02 经 3 次迭代转回 WGS84）后残差：%.5f m → 小于 GPS 噪声，可通过\n", geo.Haversine(p, back))

	fmt.Println("\n=== 4) 敏感地理信息发布前的人工复核项（程序只能提醒，不能替代判断）===")
	items := []struct {
		item string
		hit  bool
	}{
		{"POI 数据含军事管理区 / 涉密单位 / 未公开的重要设施", true},
		{"瓦片或矢量数据含高精度国界 / 领海线 / 争议地区边界", true},
		{"对外发布的底图未取得审图号或审图号与数据版本不一致", true},
		{"将 WGS84 原始坐标通过公开接口批量输出给未授权方", true},
	}
	for _, it := range items {
		flag := "必须人工复核"
		if !it.hit {
			flag = "不涉及"
		}
		fmt.Printf("- %-46s → %s\n", it.item, flag)
	}
	fmt.Println("\n工程结论：自动校验拦住「无审图号 / 坐标系混用 / 无水印 / 数据过期」四类硬伤；敏感地理信息与测绘资质属于主体资质与人工审核范围，必须由合规/法务确认后才能上线。")
}
