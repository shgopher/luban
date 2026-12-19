// 第 61 章 大数据处理 · 概论：七笔账。
// 只用 Go 标准库：不读文件、不联网、不取系统时间、不用随机数；
// 输入全部写死在 main 里，跑多少遍都是同样七行。
package main

import (
	"fmt"
	"strings"
)

func main() {
	// [1] 61.0 Spark 上手：12 个词的 WordCount，driver 内存下限。
	text := "hello spark hello is spark fast hello spark world spark hello spark"
	counts := map[string]int{}
	words := 0
	for _, w := range strings.Fields(text) {
		counts[w]++
		words++
	}
	driverMinBytes := 471859200
	driverMinMiB := driverMinBytes / (1024 * 1024)

	// [2] 61.1 Hadoop 生态：67 B 输入的读写放大，生产 7.2 MB 输入的真实计数器。
	inputBytes := 67
	mapSpill := 44 + 48
	shuffleRead, shuffleWrite, reduceRead := 92, 92, 92
	reduceOut := 36
	handTotal := inputBytes + mapSpill + shuffleRead + shuffleWrite + reduceRead + reduceOut
	handRatio := float64(handTotal) / float64(inputBytes)
	prodInput := 7200000.0
	prodIO := 7204280.0 + 24000042.0 + 36938711.0 // HDFS 读 + 本地读 + 本地写
	prodRatio := prodIO / prodInput

	// [3] 61.2 Spark 计算模型：200000 条、2000 个 key、4 个分区。
	totalRecords, keyCount, partitions := 200000, 2000, 4
	perPartition := totalRecords / partitions
	perKeyPerPart := perPartition / keyCount
	groupByRecords := totalRecords
	reduceByRecords := keyCount * partitions
	recordRatio := float64(groupByRecords) / float64(reduceByRecords)
	groupByBytes, reduceByBytes := 17551278.0, 37723.0
	byteRatio := groupByBytes / reduceByBytes
	groupBySec, reduceBySec := 60.9, 11.9
	timeRatio := groupBySec / reduceBySec

	// [4] 61.3 批处理与调度：10 个任务、关键路径 20、并行度 1/2/4/8。
	taskCount := 10
	criticalPath := 20
	parallelism := []int{1, 2, 4, 8}
	makespan := []int{30, 22, 20, 20}

	// [5] 61.4 数据倾斜：20 万条、3000 个 key、10 个分区。
	skewRecords, skewKeys, skewParts := 200000, 3000, 10
	topCount := 55141
	topShare := float64(topCount) / float64(skewRecords) * 100
	avgPerTask := float64(skewRecords) / float64(skewParts)
	principleMax, salt10Max, salt100Max := 62863.0, 25356.0, 21430.0
	prodMax, preAggKeys, saltedKeys, nullRows := 66318.0, 2842, 13417, 40000

	// [6] 61.5 Hive：480000 行、30 个分区、120 个文件、1200 个 row group。
	hiveRows, hiveParts, hiveFiles, hiveRGs := 480000, 30, 120, 1200
	fullBytes := 8.20 * 1024 * 1024
	partBytes := 1.37 * 1024 * 1024
	statBytes := 175.9 * 1024
	colBytes := 41.9 * 1024
	scrambleBytes := 1.41 * 1024 * 1024
	csvBytes, colZlibBytes := 52.31, 8.20
	matchedRows := 8640
	hiveExplainHitRows, hiveExplainHitBytes := 30, 14100
	hiveExplainAllRows, hiveExplainAllBytes := 150, 70500

	// [7] 61.6 批流一体：一小时窗口、5% 迟到、水位 10s。
	batchGMV := 360000000.0
	streamGMV := 358564500.0
	shortYuan := batchGMV - streamGMV
	shortPct := shortYuan / batchGMV * 100
	dayShortWan := shortYuan * 24 / 10000
	fullScanGB, incrScanGB := 15552.0, 176.8
	fullCost, incrCost := 317.0, 9.54
	monthFull, monthIncrReconcile := 9511.0, 603.0
	fixedCost, hourlyCost, dailyGB, perGB := 6.0, 30.0, 86.4, 0.02
	crossSeconds := 86400 * fixedCost / (24*hourlyCost - dailyGB*perGB)
	crossMinutes := crossSeconds / 60

	fmt.Printf("[1] Spark 上手：%d 个词 → hello=%d spark=%d is=%d fast=%d world=%d；driver 下限 %s B（%d MiB），900m worker 上申请 2g 被杀（退出码 137）\n",
		words, counts["hello"], counts["spark"], counts["is"], counts["fast"], counts["world"], comma(driverMinBytes), driverMinMiB)
	fmt.Printf("[2] Hadoop 生态：%d B 输入 → 67+92+92+92+92+36 = %d B（%.2f 倍）；Combine 12→5；生产 7.2 MB 输入 → %s B 读写（%.1f 倍）\n",
		inputBytes, handTotal, handRatio, comma(int(prodIO)), prodRatio)
	fmt.Printf("[3] Spark 计算模型：%d 条 / %d key / %d 分区 → 每分区 %d 条、每 key 每分区 %d 条；groupByKey %d 条对 reduceByKey %d 条（%.1f 倍）；实测 %s B 对 %s B（%.1f 倍），%.1fs 对 %.1fs（%.1f 倍）\n",
		totalRecords, keyCount, partitions, perPartition, perKeyPerPart, groupByRecords, reduceByRecords, recordRatio,
		comma(int(groupByBytes)), comma(int(reduceByBytes)), byteRatio, groupBySec, reduceBySec, timeRatio)
	fmt.Printf("[4] 批处理与调度：%d 个任务，关键路径 %d（1→2→4→5→9→10）；P=%d/%d/%d/%d makespan=%d/%d/%d/%d；P=4 时排进 20，P=8 没有收益\n",
		taskCount, criticalPath, parallelism[0], parallelism[1], parallelism[2], parallelism[3],
		makespan[0], makespan[1], makespan[2], makespan[3])
	fmt.Printf("[5] 数据倾斜：%d 条 / %d key / %d 分区，最高频 key %s（%.1f%%）；原理版 %.2f× → 加盐 10 个 %.2f× → 100 个 %.2f×；生产 groupByKey %s 条（%.2f×），预聚合 shuffle key %s→%s；加盐不二次合并 key %s→%s；null %s 全进 1 个分区（%.2f×）\n",
		skewRecords, skewKeys, skewParts, comma(topCount), topShare,
		principleMax/avgPerTask, salt10Max/avgPerTask, salt100Max/avgPerTask,
		comma(int(prodMax)), prodMax/avgPerTask,
		comma(200000), comma(preAggKeys), comma(preAggKeys), comma(saltedKeys), comma(nullRows), float64(nullRows)/(float64(nullRows)/float64(skewParts)))
	fmt.Printf("[6] Hive：%s 行 / %d 分区 / %d 文件 / %d row group；全表 %.2f MB → 分区 5/30 %.2f MB（%.1f 倍）→ 统计 25/200 %.1f KB（%.1f 倍）→ 列 2/8 %.1f KB（%.1f 倍），命中 %s 行；金额打散 %.2f MB（%.1f 倍）；列存压缩 %.2f→%.2f MB（%.2f 倍）；真实 Hive EXPLAIN：%d 行 / %s B 对 %d 行 / %s B\n",
		comma(hiveRows), hiveParts, hiveFiles, hiveRGs,
		fullBytes/(1024*1024), partBytes/(1024*1024), fullBytes/partBytes,
		statBytes/1024, fullBytes/statBytes,
		colBytes/1024, fullBytes/colBytes, comma(matchedRows),
		scrambleBytes/(1024*1024), scrambleBytes/statBytes,
		csvBytes, colZlibBytes, csvBytes/colZlibBytes,
		hiveExplainHitRows, comma(hiveExplainHitBytes), hiveExplainAllRows, comma(hiveExplainAllBytes))
	fmt.Printf("[7] 批流一体：同一窗口 GMV %.4f 亿对 %.1f 亿，差 %.0f 万（%.2f%%，%s 元/小时，24 小时约 %s 万）；增量 %.1f GB 对全量 %s GB（%.1f 倍），单次 %.2f 元对 %.0f 元，月成本 %s→%d 元（省 %.1f%%）；交叉点 %.0f 秒（%.1f 分钟）\n",
		batchGMV/1e8-shortYuan/1e8, batchGMV/1e8, shortYuan/10000, shortPct, comma(int(shortYuan)), comma(int(dayShortWan)),
		incrScanGB, comma(int(fullScanGB)), fullScanGB/incrScanGB,
		incrCost, fullCost, comma(int(monthFull)), int(monthIncrReconcile), (monthFull-monthIncrReconcile)/monthFull*100,
		crossSeconds, crossMinutes)
}

func comma(n int) string {
	s := fmt.Sprintf("%d", n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
