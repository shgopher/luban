package main

// 第 54 章概论的五件事：把「测过的字节原样跑到生产」拆成五道可复跑的判断。
// 纯标准库，不联网、不读系统时间、不用随机数；输入全部写死，便于手算对齐。
// 原理与生产在概论里是同一段判断，真实组件与回显见 54.1–54.5 各节。

import (
	"crypto/sha256"
	"fmt"
)

// digest8：取内容 sha256 的前 8 个十六进制字符当身份。真实 digest 是完整 64 位，
// 这里截短只为让手算与输出好读，判定逻辑不变（改一字节就变）。
func digest8(s string) string {
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", sum[:4])
}

// promote：按 digest 晋升时，升级前后引用的字节身份。
// 返回 测试环境跑的 digest 与 生产实际拉到的 digest。
func promote(tagDigest, prodDigest string) (string, string, bool) {
	return tagDigest, prodDigest, tagDigest == prodDigest
}

// converge：编排把实际副本数推向期望，判断收敛；再用期望状态对账。
// 返回 收敛后副本数、收敛后是否一致、收敛前是否漂移。
func converge(desired, actual int) (int, bool, bool) {
	drifted := desired != actual // 收敛前：期望与实际不一致即漂移
	after := desired             // 控制器反复把实际推向期望
	return after, after == desired, drifted
}

// classify：环境差异分级。白名单内的差异放行，白名单外的阻断。
// 返回 级别与默认模式退出码（报告模式恒为 0）。
func classify(inWhitelist, changed bool) (string, int) {
	if !changed {
		return "SAME", 0
	}
	if inWhitelist {
		return "WARN", 0
	}
	return "FATAL", 1
}

// injectAt：配置注入时机决定改值要不要重建/重启。
// 返回 是否需要新制品、是否需要重启进程。
func injectAt(stage string) (bool, bool) {
	switch stage {
	case "build": // 构建期注入=焊死在制品里
		return true, true
	case "start": // 启动期注入=不改制品但要重启
		return false, true
	default: // run 运行期可热读
		return false, false
	}
}

func main() {
	// [1] 制品：同一 tag 先后指向两份字节，身份看 digest 不看名字。
	a, b := digest8("build-A"), digest8("build-B")
	_, _, same := promote(a, b)
	fmt.Printf("[1] 制品：tag=1.2.0 先是 %s 后被覆盖成 %s；同名=%t，同字节=%t\n", a, b, a == b, same)

	// [2] 仓库：按 tag 拉拿到覆盖后的字节，按 digest 拉锁死原字节。
	pullByTag, pullByDigest := b, a
	fmt.Printf("[2] 仓库：按 tag 拉→%s（会变）；按 digest %s 拉→%s（锁死）\n", pullByTag, a, pullByDigest)

	// [3] 编排：期望 3 副本、实际 1；控制器收敛到 3，对账判漂移。
	after, consistent, drifted := converge(3, 1)
	fmt.Printf("[3] 编排：期望3 实际1 → 收敛后%d，已一致=%t，收敛前漂移=%t；失败沿历史版本退\n", after, consistent, drifted)

	// [4] 一致性：五处差异，只有白名单外的阻断（默认退出 1）。
	items := []struct {
		key, white string
		changed    bool
	}{
		{"artifact", "no", true},  // 制品变了：FATAL
		{"schema", "no", true},    // 数据结构版本：FATAL
		{"chart", "yes", true},    // 编排小版本：白名单内 WARN
		{"db.pool", "yes", true},  // 连接池参数：白名单内 WARN
		{"redis", "no", false},    // 没变：SAME
	}
	fatal, warn := 0, 0
	for _, it := range items {
		level, code := classify(it.white == "yes", it.changed)
		if code == 1 {
			fatal++
		} else if level == "WARN" {
			warn++
		}
	}
	fmt.Printf("[4] 一致性：FATAL=%d WARN=%d；有 FATAL → 默认 exit1，报告模式 exit0\n", fatal, warn)

	// [5] 注入：三处配置分别在构建期/启动期/运行期注入，改值代价不同。
	for _, s := range []string{"build", "start", "run"} {
		rebuild, restart := injectAt(s)
		fmt.Printf("[5] 注入 %-5s：改值→重建制品=%t，重启进程=%t\n", s, rebuild, restart)
	}
}
