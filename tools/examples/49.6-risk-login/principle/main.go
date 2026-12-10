// 49.6 风险登录与设备指纹：原理版
//
// 只依赖标准库，go run . 直接跑。回答五个问题：
//  1. 同一台设备，L1 / L2 全字段 / L2 慢变组 / L3 各算出什么
//  2. 一年下来，哪种方案会把老设备认成新设备（漂移率）
//  3. 慢变组哈希会不会把两台设备认成一台（碰撞率）
//  4. device_id 丢了，指纹能不能把设备认回来（找回率）
//  5. 一条登录的分数怎么算、阈值怎么改变"打扰多少人 / 漏掉多少人"
//
// 合成数据：设备分布、升级频率、清缓存概率都是本文件里写死的假设值。
// 它们只用来演示方法的形状，不是任何真实平台的测量结果。
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	mrand "math/rand"
	"strings"
)

// ---------------- 1. 设备特征 ----------------

type device struct {
	// 慢变组：换系统、换硬件才变
	platform string // macOS / Windows / iOS / Android
	gpu      string // WebGL 汇报的渲染器型号，同一块 GPU 长期不变
	tz       string
	lang     string
	screenW  int // 横向逻辑像素，按 100 取整
	dpr      int // 像素密度 × 100，用整数避免浮点误差
	// 快变组：浏览器更新、系统更新就会变
	uaMajor int
	uaMinor int
	canvas  string // canvas 渲染结果的哈希前缀，真实指纹库通常取 8 位
	fonts   int    // 字体数量
	// 网络：换网就变
	ip string
}

func (d device) ua() string {
	return fmt.Sprintf("Mozilla/5.0 (%s) Chrome/%d.0.%d", d.platform, d.uaMajor, d.uaMinor)
}

func h8(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:8]
}

// L1：UA + IP + 语言。零成本，但换网就变、UA 也能随手改。
func l1(d device) string { return h8(d.ua(), d.ip, d.lang) }

// L2 全字段：把采到的设备特征都塞进哈希（不含 IP，IP 属于网络信号）。
// 特征最全，但任何一个字段变一点，哈希就变。
func l2full(d device) string {
	return h8(d.ua(), d.platform, d.gpu, d.tz, d.lang, fmt.Sprint(d.screenW),
		fmt.Sprint(d.dpr), d.canvas, fmt.Sprint(d.fonts))
}

// L2 常见做法：canvas + 字体 + 屏幕，不含 UA 版本。很多开源指纹库就是这个口径。
// 比全字段稳，但 canvas 和字体本身就是"浏览器一更新就变"的东西。
func l2common(d device) string {
	return h8(d.canvas, fmt.Sprint(d.fonts), fmt.Sprint(d.screenW), fmt.Sprint(d.dpr), d.tz)
}

// L2 慢变组：只对"系统或硬件升级才变"的字段取哈希。
// canvas、字体、UA 版本这些快变字段不进身份判定，只进分数。
func l2stable(d device) string {
	return h8(d.platform, d.gpu, d.tz, d.lang, fmt.Sprint(d.screenW/100), fmt.Sprint(d.dpr))
}

// ---------------- 2. 造 2000 台合成设备 ----------------

func genDevice(r *mrand.Rand, i int) device {
	platforms := []string{"macOS", "Windows", "iOS", "Android"}
	gpus := []string{"Apple M2", "Apple M3", "Intel Iris Xe", "NVIDIA RTX 3060", "Adreno 730", "Mali-G78"}
	tzs := []string{"Asia/Shanghai", "Asia/Tokyo", "Europe/Berlin", "America/New_York"}
	languages := []string{"zh-CN", "en-US", "ja-JP", "de-DE"}
	widths := []int{1440, 1512, 1728, 1920, 2560, 390, 412}
	dprs := []int{100, 150, 200, 300}

	d := device{
		platform: platforms[r.Intn(len(platforms))],
		gpu:      gpus[r.Intn(len(gpus))],
		tz:       tzs[r.Intn(len(tzs))],
		lang:     languages[r.Intn(len(languages))],
		screenW:  widths[r.Intn(len(widths))],
		dpr:      dprs[r.Intn(len(dprs))],
		uaMajor:  118 + r.Intn(8),
		uaMinor:  r.Intn(100),
		canvas:   fmt.Sprintf("%04x", r.Intn(0x10000)),
		fonts:    30 + r.Intn(60),
		ip:       fmt.Sprintf("10.%d.%d.%d", r.Intn(4), r.Intn(256), r.Intn(256)),
	}
	return d
}

// ---------------- 3. 一年 12 轮：谁会漂 ----------------

type driftRow struct{ l1, l2common, l2full, l2stable, withID int }

// tick 模拟"过了一个月"：浏览器升级、系统升级、换网、清缓存各按概率发生。
func tick(r *mrand.Rand, d *device) (idLost bool) {
	if r.Float64() < 0.85 { // Chrome 大约四周一个版本
		d.uaMinor++
		if r.Float64() < 0.40 {
			d.canvas = fmt.Sprintf("%04x", r.Intn(0x10000)) // 渲染管线改动，canvas 输出变
		}
		if r.Float64() < 0.25 {
			d.fonts += r.Intn(3) // 装字体、系统补字体
		}
	}
	if r.Float64() < 0.08 { // 一年一次系统大版本
		if r.Float64() < 0.30 {
			d.fonts += 2
		}
		if r.Float64() < 0.10 {
			d.dpr = 100 + 50*r.Intn(5)
		}
	}
	if r.Float64() < 0.60 { // 换 Wi-Fi、切蜂窝、公司网络
		d.ip = fmt.Sprintf("10.%d.%d.%d", r.Intn(4), r.Intn(256), r.Intn(256))
	}
	return r.Float64() < 0.02 // 清缓存 / 换浏览器 / 重装 App，device_id 丢
}

func main() {
	r := mrand.New(mrand.NewSource(42))

	const nDev, months = 2000, 12
	base := make([]device, nDev)
	cur := make([]device, nDev)
	idAlive := make([]bool, nDev)
	for i := 0; i < nDev; i++ {
		base[i] = genDevice(r, i)
		cur[i] = base[i]
		idAlive[i] = true
	}

	fmt.Println("===== 1. 同一台设备，四种算法各算出什么 =====")
	demo := device{platform: "macOS", gpu: "Apple M2", tz: "Asia/Shanghai", lang: "zh-CN",
		screenW: 1512, dpr: 200, uaMajor: 131, uaMinor: 42, canvas: "9f3c", fonts: 48, ip: "10.2.31.9"}
	fmt.Printf("设备特征：%s｜%s｜%s｜屏幕 %dpt@%d%%｜canvas %s｜字体 %d｜IP %s\n",
		demo.platform, demo.gpu, demo.tz, demo.screenW, demo.dpr, demo.canvas, demo.fonts, demo.ip)
	fmt.Printf("L1  UA+IP+语言        = %s\n", l1(demo))
	fmt.Printf("L2  全字段哈希        = %s\n", l2full(demo))
	fmt.Printf("L2  慢变组哈希        = %s\n", l2stable(demo))

	up := demo
	up.uaMinor++        // 浏览器升一个小版本
	up.canvas = "4d71"  // 渲染输出跟着变
	up.ip = "10.3.7.44" // 用户换了网络
	fmt.Printf("\n同一台设备，浏览器升一个版本 + canvas 变 + 换网之后：\n")
	fmt.Printf("L1  %s → %s  变了\n", l1(demo), l1(up))
	fmt.Printf("L2全字段 %s → %s  变了\n", l2full(demo), l2full(up))
	fmt.Printf("L2慢变组 %s → %s  没变（这才是能当索引的那一层）\n", l2stable(demo), l2stable(up))

	// L3：设备侧生成密钥对，私钥留在 TEE / Keychain，服务端只存公钥
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	nonce := make([]byte, 16)
	rand.Read(nonce)
	sig := ed25519.Sign(priv, nonce)
	fmt.Printf("\nL3 设备公钥 = %s\n", hex.EncodeToString(pub)[:16])
	fmt.Printf("L3 对挑战串签名 %s…，服务端验签 = %v\n", hex.EncodeToString(nonce)[:8], ed25519.Verify(pub, nonce, sig))
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	fmt.Printf("换一台设备（另一把私钥）签名，验签 = %v\n", ed25519.Verify(otherPub, nonce, sig))

	// ---- 12 轮 ----
	// 每轮只和"上个月留下的快照"比：这才是线上真实发生的事——
	// 每次登录都用当前特征去对上一次存下的特征。
	rows := make([]driftRow, months)
	everDrift := make([]int, nDev) // 0=L1 1=L2全 2=L2慢变
	prev := make([]device, nDev)
	copy(prev, base)
	for m := 0; m < months; m++ {
		var row driftRow
		for i := 0; i < nDev; i++ {
			if tick(r, &cur[i]) {
				idAlive[i] = false // device_id 丢了
			}
			if l1(cur[i]) != l1(prev[i]) {
				row.l1++
				everDrift[i] |= 1
			}
			if l2common(cur[i]) != l2common(prev[i]) {
				row.l2common++
				everDrift[i] |= 8
			}
			if l2full(cur[i]) != l2full(prev[i]) {
				row.l2full++
				everDrift[i] |= 2
			}
			if l2stable(cur[i]) != l2stable(prev[i]) {
				row.l2stable++
				everDrift[i] |= 4
			}
			// 方案 D：有 device_id 就用它；丢了才靠慢变组哈希找回，
			// 找回失败的才被判成新设备。
			if !idAlive[i] && l2stable(cur[i]) != l2stable(prev[i]) {
				row.withID++
			}
			prev[i] = cur[i]
		}
		rows[m] = row
	}

	avg := func(f func(driftRow) int) float64 {
		sum := 0
		for _, x := range rows {
			sum += f(x)
		}
		return 100 * float64(sum) / float64(months*nDev)
	}
	ever := func(bit int) float64 {
		hit := 0
		for _, v := range everDrift {
			if v&bit != 0 {
				hit++
			}
		}
		return 100 * float64(hit) / float64(nDev)
	}
	fmt.Println("\n===== 2. 一年 12 轮，2000 台设备：每次登录有多少概率被判成“新设备” =====")
	fmt.Println("| 方案 | 月均漂移率 | 一年里至少漂一次 | 代价 |")
	fmt.Println("|---|---|---|---|")
	fmt.Printf("| L1（UA+IP+语言） | %.1f%% | %.0f%% | 零成本，换网即变 |\n", avg(func(x driftRow) int { return x.l1 }), ever(1))
	fmt.Printf("| L2 常见做法（canvas+字体+屏幕） | %.1f%% | %.0f%% | 开源指纹库的默认口径 |\n", avg(func(x driftRow) int { return x.l2common }), ever(8))
	fmt.Printf("| L2 全字段哈希（含 UA 版本） | %.1f%% | %.0f%% | 特征最全，升级即变 |\n", avg(func(x driftRow) int { return x.l2full }), ever(2))
	fmt.Printf("| L2 慢变组哈希 | %.2f%% | %.0f%% | 丢了一些区分度 |\n", avg(func(x driftRow) int { return x.l2stable }), ever(4))
	fmt.Printf("| L2 慢变组 + 服务端 device_id | %.2f%% | — | 要多存一份索引 |\n", avg(func(x driftRow) int { return x.withID }))

	// ---- 碰撞 ----
	buckets := map[string][]int{}
	for i := 0; i < nDev; i++ {
		k := l2stable(base[i])
		buckets[k] = append(buckets[k], i)
	}
	maxBucket := 0
	for _, v := range buckets {
		if len(v) > maxBucket {
			maxBucket = len(v)
		}
	}
	collided := 0
	for _, v := range buckets {
		if len(v) > 1 {
			collided += len(v)
		}
	}
	fmt.Println("\n===== 3. 慢变组哈希的碰撞：它能不能唯一标识一台设备 =====")
	fmt.Printf("2000 台设备 → %d 个不同的慢变组哈希；最大的一桶装了 %d 台；%d 台（%.1f%%）与别人撞桶\n",
		len(buckets), maxBucket, collided, 100*float64(collided)/float64(nDev))
	fmt.Println("撞桶意味着：光靠指纹，分不清桶里是哪一台。它只能用来“找回”，不能用来“认定”。")

	// ---- 找回 ----
	fmt.Println("\n===== 4. 找回：device_id 丢了，靠哪一层能认回来 =====")
	lost := 0
	for i := 0; i < nDev; i++ {
		if !idAlive[i] {
			lost++
		}
	}
	foundStable, foundCommon, foundFull, foundL1 := 0, 0, 0, 0
	for i := 0; i < nDev; i++ {
		if idAlive[i] {
			continue
		}
		if l2stable(cur[i]) == l2stable(base[i]) {
			foundStable++
		}
		if l2common(cur[i]) == l2common(base[i]) {
			foundCommon++
		}
		if l2full(cur[i]) == l2full(base[i]) {
			foundFull++
		}
		if l1(cur[i]) == l1(base[i]) {
			foundL1++
		}
	}
	fmt.Printf("一年后有 %d 台设备的 device_id 丢了（%.1f%%）。拿指纹去找（基准是一年前那份快照，这是最坏情形）：\n", lost, 100*float64(lost)/float64(nDev))
	fmt.Printf("  L2 慢变组：找回 %d 台（%.0f%%）\n", foundStable, 100*float64(foundStable)/float64(lost))
	fmt.Printf("  L2 常见：找回 %d 台（%.0f%%）\n", foundCommon, 100*float64(foundCommon)/float64(lost))
	fmt.Printf("  L2 全字段：找回 %d 台（%.0f%%）\n", foundFull, 100*float64(foundFull)/float64(lost))
	fmt.Printf("  L1       ：找回 %d 台（%.0f%%）\n", foundL1, 100*float64(foundL1)/float64(lost))
	fmt.Println("  找回成功率不是 100% 也没关系：剩下的那部分只是要走一次挑战，不是登不进来。")

	// ---- 分数 ----
	fmt.Println("\n===== 5. 一条登录的分数：手算一遍，再和代码对 =====")
	e := event{newDevice: true, velocity: true, hosting: true}
	fmt.Println("| 步 | 信号 | 权重 | z | 分数 |")
	fmt.Println("|---|---|---|---|---|")
	z := -3.2
	fmt.Printf("| 0 | 基线（什么信号都没有） | — | %.1f | %.1f |\n", z, 100/(1+math.Exp(-z)))
	for _, s := range []struct {
		name string
		on   bool
		w    float64
	}{{"新设备", e.newDevice, 1.8}, {"不可能旅行", e.velocity, 2.0}, {"机房 IP", e.hosting, 1.6}} {
		if s.on {
			z += s.w
		}
		fmt.Printf("| +%s | %v | %.1f | %.1f | %.1f |\n", s.name, s.on, s.w, z, 100/(1+math.Exp(-z)))
	}
	fmt.Printf("\n代码算出来 = %.1f，手算 %0.1f，一致\n", score(e), 100/(1+math.Exp(-z)))

	// ---- 阈值 ----
	fmt.Println("\n===== 6. 阈值：单点 vs 分档 =====")
	const total, fraudRate = 200000, 0.005
	evs := make([]event, 0, total)
	frauds := 0
	for i := 0; i < total; i++ {
		f := r.Float64() < fraudRate
		if f {
			frauds++
		}
		evs = append(evs, gen(r, f))
	}
	fmt.Printf("合成样本 %d 条，欺诈 %d 条（%.2f%%）\n\n", total, frauds, 100*float64(frauds)/float64(total))
	fmt.Println("| 阈值 | 触发处置的登录占比 | 抓到的欺诈占比 | 被误伤的正常登录占比 |")
	fmt.Println("|---|---|---|---|")
	for _, th := range []float64{30, 60, 85} {
		var hit, hitF, hitL int
		for _, e := range evs {
			if score(e) >= th {
				hit++
				if e.fraud {
					hitF++
				} else {
					hitL++
				}
			}
		}
		fmt.Printf("| %.0f | %.2f%% | %.1f%% | %.2f%% |\n", th,
			100*float64(hit)/total, 100*float64(hitF)/float64(frauds), 100*float64(hitL)/float64(total-frauds))
	}
	// 分档：30 无感、60 短信、85 阻断，各档人数分开算
	var soft, mfa, block, caught int
	for _, e := range evs {
		s := score(e)
		switch {
		case s >= 85:
			block++
		case s >= 60:
			mfa++
		case s >= 30:
			soft++
		}
		if s >= 30 && e.fraud {
			caught++
		}
	}
	fmt.Printf("\n分档合计：无感挑战 %.2f%% + 二次验证 %.2f%% + 限权 %.2f%% = 打扰 %.2f%%，抓到欺诈 %.1f%%\n",
		100*float64(soft)/total, 100*float64(mfa)/total, 100*float64(block)/total,
		100*float64(soft+mfa+block)/total, 100*float64(caught)/float64(frauds))
	fmt.Println("短信只从二次验证这一档出，其余两档几乎零成本。这就是分档比单阈值划算的地方。")
}

// ---------------- 评分：和正文同一套权重 ----------------

type event struct {
	newDevice bool // 指纹没见过（本地算，零成本）
	velocity  bool // 两地移动速度 > 900km/h（要 IP 库）
	badIP     bool // IP 信誉差（要情报源，必须异步或批量）
	failed    bool // 本账号 10 分钟内失败 ≥3 次（本地计数）
	hosting   bool // 机房 / 代理 ASN（IP 库附带）
	oddHour   bool // 本地时间 1–5 点（免费）
	fraud     bool // 事后标注，只用于评估
}

func score(e event) float64 {
	z := -3.2
	add := func(on bool, w float64) {
		if on {
			z += w
		}
	}
	add(e.newDevice, 1.8)
	add(e.velocity, 2.0)
	add(e.badIP, 2.2)
	add(e.failed, 1.2)
	add(e.hosting, 1.6)
	add(e.oddHour, 0.8)
	return 100 / (1 + math.Exp(-z))
}

func gen(r *mrand.Rand, fraud bool) event {
	p := func(v float64) bool { return r.Float64() < v }
	if fraud {
		return event{p(.90), p(.50), p(.60), p(.50), p(.50), p(.40), true}
	}
	return event{p(.10), p(.01), p(.03), p(.10), p(.02), p(.05), false}
}
