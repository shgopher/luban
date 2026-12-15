// 原理版：快照链与备份成本账。全部用整数算，方便手算核对；不依赖云账号。
// 输入固定：100 块 1 TiB 云盘、日变更率 5%、快照保留 7 天（1 全量 + 6 增量）。
// 单价固定为示例假设（美元 / GB·月），不是任一厂商的实时报价；改常量即可复跑。
package main

import "fmt"

const (
	vols    = 100 // 云盘数量
	tibMiB  = 1024 * 1024
	changeP = 5 // 日变更率，百分数
	days    = 7 // 快照保留天数
	keepDay = 30
	rateMiB = 200 // 单流恢复速度，MiB/s
	// 单价：十分之一美分 / GB·月，用整数避免浮点漂移
	pBlock = 50 // $0.050/GB·月，块存储快照
	pStd   = 23 // $0.023/GB·月，对象标准层
	pArc   = 4  // $0.004/GB·月，对象归档层
)

func usd(tenthsCents int64) string {
	return fmt.Sprintf("$%d.%02d", tenthsCents/1000, (tenthsCents%1000)/10)
}

func main() {
	pct := int64(100 + (days-1)*changeP) // 130
	chainMiB := int64(vols) * tibMiB * pct / 100
	fullMiB := int64(vols) * int64(keepDay) * tibMiB
	changedMiB := int64(vols) * tibMiB * changeP / 100
	gib := func(mib int64) int64 { return mib / 1024 }

	fmt.Printf("单卷 7 天快照：1 TiB × %d%% = %.2f TiB\n", pct, float64(pct)/100)
	fmt.Printf("100 卷合计：%d GiB\n", gib(chainMiB))
	fmt.Printf("日变更量：100 TiB × %d%% = %d GiB/天\n", changeP, gib(changedMiB))
	fmt.Printf("成本（示例单价）：块快照 %s/月，对象标准 %s/月，对象归档 %s/月\n",
		usd(gib(chainMiB)*pBlock), usd(gib(chainMiB)*pStd), usd(gib(chainMiB)*pArc))
	fmt.Printf("每日全量保留 30 天：%d GiB，标准 %s/月，归档 %s/月\n",
		gib(fullMiB), usd(gib(fullMiB)*pStd), usd(gib(fullMiB)*pArc))
	secs := int64(tibMiB) / rateMiB
	fmt.Printf("1 TiB @ %d MiB/s 单流恢复：%d 秒 ≈ %d.%d 分钟\n", rateMiB, secs, (secs*10+30)/60/10, (secs*10+30)/60%10)
}
